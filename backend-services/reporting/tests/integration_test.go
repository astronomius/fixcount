package tests

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"log"
	"net"
	"sync"
	"testing"
	"time"

	duckdb "github.com/marcboeker/go-duckdb"
	rdb "github.com/mydungeon/self-accounting-microservices/backend-services/reporting/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/reporting/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/reporting/server"
	"github.com/mydungeon/self-accounting-microservices/backend-services/reporting/worker"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// mockLedgerService serves WatchJournalEntries stream and tracks requests
type mockLedgerService struct {
	pb.UnimplementedLedgerServiceServer
	mu             sync.Mutex
	calls          []string // starting_after_id values
	publishCh      chan *pb.JournalEntry
	initialEntries []*pb.JournalEntry
}

func (m *mockLedgerService) WatchJournalEntries(req *pb.WatchJournalEntriesRequest, stream pb.LedgerService_WatchJournalEntriesServer) error {
	m.mu.Lock()
	m.calls = append(m.calls, req.GetStartingAfterId())
	startingAfter := req.GetStartingAfterId()
	m.mu.Unlock()

	sending := false
	if startingAfter == "" {
		sending = true
	}
	for _, entry := range m.initialEntries {
		if !sending {
			if entry.Id == startingAfter {
				sending = true
			}
			continue
		}
		if err := stream.Send(&pb.WatchJournalEntriesResponse{Entry: entry}); err != nil {
			return err
		}
	}

	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case entry := <-m.publishCh:
			if err := stream.Send(&pb.WatchJournalEntriesResponse{Entry: entry}); err != nil {
				return err
			}
		}
	}
}

type mockAccountClient struct {
	pb.AccountServiceClient
	accounts []*pb.Account
}

func (m *mockAccountClient) ListAccounts(ctx context.Context, req *pb.ListAccountsRequest, opts ...grpc.CallOption) (*pb.ListAccountsResponse, error) {
	var filtered []*pb.Account
	for _, acc := range m.accounts {
		if acc.OrgId == req.GetContext().GetOrgId() {
			filtered = append(filtered, acc)
		}
	}
	return &pb.ListAccountsResponse{Accounts: filtered}, nil
}

func TestCheckpointCatchUpResilience(t *testing.T) {
	// 1. Setup in-memory DuckDB
	dbConn, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatalf("failed to open duckdb: %v", err)
	}
	defer dbConn.Close()

	if err := rdb.SetupSchema(dbConn); err != nil {
		t.Fatalf("failed to setup schema: %v", err)
	}

	// 2. Start mock ledger gRPC server
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer lis.Close()

	grpcServer := grpc.NewServer()
	mockLedger := &mockLedgerService{
		publishCh: make(chan *pb.JournalEntry, 10),
		initialEntries: []*pb.JournalEntry{
			{
				Id:    "entry-1",
				OrgId: "org-1",
				Memo:  "First entry",
				Date:  timestamppb.New(time.Now().Add(-10 * time.Minute)),
				Lines: []*pb.EntryLine{
					{AccountId: "acc-1", Debit: &pb.Money{Amount: 100, Currency: "USD", Scale: 2}},
					{AccountId: "acc-2", Credit: &pb.Money{Amount: 100, Currency: "USD", Scale: 2}},
				},
			},
			{
				Id:    "entry-2",
				OrgId: "org-1",
				Memo:  "Second entry",
				Date:  timestamppb.New(time.Now().Add(-5 * time.Minute)),
				Lines: []*pb.EntryLine{
					{AccountId: "acc-1", Debit: &pb.Money{Amount: 200, Currency: "USD", Scale: 2}},
					{AccountId: "acc-2", Credit: &pb.Money{Amount: 200, Currency: "USD", Scale: 2}},
				},
			},
		},
	}
	pb.RegisterLedgerServiceServer(grpcServer, mockLedger)
	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("grpc server stopped: %v", err)
		}
	}()
	defer grpcServer.GracefulStop()

	// 3. Start worker
	workerCtx, workerCancel := context.WithCancel(context.Background())
	syncWorker := worker.NewSyncWorker(dbConn, worker.SyncWorkerConfig{
		OrgID:             "org-1",
		LedgerServiceAddr: lis.Addr().String(),
		BatchSize:         1,
		FlushInterval:     50 * time.Millisecond,
		RetryInitialDelay: 10 * time.Millisecond,
		RetryMaxDelay:     100 * time.Millisecond,
	})
	go syncWorker.Start(workerCtx)

	// Wait for worker to ingest entry-1 and entry-2
	time.Sleep(300 * time.Millisecond)

	// Verify entries exist in database
	var count int
	err = dbConn.QueryRow("SELECT COUNT(*) FROM journal_entries").Scan(&count)
	if err != nil {
		t.Fatalf("failed to query entries: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 entries, got %d", count)
	}

	// 4. Disconnect (cancel worker context)
	workerCancel()
	time.Sleep(100 * time.Millisecond)

	// Add more entries to mock ledger service
	mockLedger.mu.Lock()
	mockLedger.initialEntries = append(mockLedger.initialEntries,
		&pb.JournalEntry{
			Id:    "entry-3",
			OrgId: "org-1",
			Memo:  "Third entry",
			Date:  timestamppb.New(time.Now().Add(-2 * time.Minute)),
			Lines: []*pb.EntryLine{
				{AccountId: "acc-1", Debit: &pb.Money{Amount: 300, Currency: "USD", Scale: 2}},
				{AccountId: "acc-2", Credit: &pb.Money{Amount: 300, Currency: "USD", Scale: 2}},
			},
		},
		&pb.JournalEntry{
			Id:    "entry-4",
			OrgId: "org-1",
			Memo:  "Fourth entry",
			Date:  timestamppb.New(time.Now().Add(-1 * time.Minute)),
			Lines: []*pb.EntryLine{
				{AccountId: "acc-1", Debit: &pb.Money{Amount: 400, Currency: "USD", Scale: 2}},
				{AccountId: "acc-2", Credit: &pb.Money{Amount: 400, Currency: "USD", Scale: 2}},
			},
		},
	)
	mockLedger.mu.Unlock()

	// 5. Restart worker
	workerCtx2, workerCancel2 := context.WithCancel(context.Background())
	defer workerCancel2()

	go syncWorker.Start(workerCtx2)
	time.Sleep(300 * time.Millisecond)

	// Verify entries exist in database
	err = dbConn.QueryRow("SELECT COUNT(*) FROM journal_entries").Scan(&count)
	if err != nil {
		t.Fatalf("failed to query entries: %v", err)
	}
	if count != 4 {
		t.Errorf("expected 4 entries after reconnection, got %d", count)
	}

	// Verify checkpoint starting_after_id was passed correctly
	mockLedger.mu.Lock()
	defer mockLedger.mu.Unlock()
	if len(mockLedger.calls) < 2 {
		t.Fatalf("expected at least 2 stream calls, got %d", len(mockLedger.calls))
	}
	if mockLedger.calls[0] != "" {
		t.Errorf("expected first call starting_after_id to be empty, got %q", mockLedger.calls[0])
	}
	if mockLedger.calls[1] != "entry-2" {
		t.Errorf("expected second call starting_after_id to be 'entry-2', got %q", mockLedger.calls[1])
	}
}

func TestRLSDataIsolation(t *testing.T) {
	dbConn, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatalf("failed to open duckdb: %v", err)
	}
	defer dbConn.Close()

	if err := rdb.SetupSchema(dbConn); err != nil {
		t.Fatalf("failed to setup schema: %v", err)
	}

	// Seed accounts for Tenant A and Tenant B
	accClient := &mockAccountClient{
		accounts: []*pb.Account{
			{Id: "acc-a1", OrgId: "tenant-a", Code: "1000", Name: "Cash A", Type: pb.AccountType_ACCOUNT_TYPE_ASSET},
			{Id: "acc-a2", OrgId: "tenant-a", Code: "2000", Name: "AP A", Type: pb.AccountType_ACCOUNT_TYPE_LIABILITY},
			{Id: "acc-b1", OrgId: "tenant-b", Code: "1000", Name: "Cash B", Type: pb.AccountType_ACCOUNT_TYPE_ASSET},
			{Id: "acc-b2", OrgId: "tenant-b", Code: "2000", Name: "AP B", Type: pb.AccountType_ACCOUNT_TYPE_LIABILITY},
		},
	}

	// Ingest transactional lines directly using duckdb appender
	rawConn, err := dbConn.Conn(context.Background())
	if err != nil {
		t.Fatalf("failed to get connection: %v", err)
	}
	defer rawConn.Close()

	err = rawConn.Raw(func(driverConn interface{}) error {
		dc := driverConn.(driver.Conn)

		dtx, err := dc.Begin()
		if err != nil {
			return err
		}
		committed := false
		defer func() {
			if !committed {
				dtx.Rollback()
			}
		}()

		entryApp, err := duckdb.NewAppenderFromConn(dc, "", "journal_entries")
		if err != nil {
			return err
		}
		defer entryApp.Close()

		lineApp, err := duckdb.NewAppenderFromConn(dc, "", "entry_lines")
		if err != nil {
			return err
		}
		defer lineApp.Close()

		// Tenant A Entry
		entryApp.AppendRow("je-a", "tenant-a", "Tenant A memo", time.Now())
		lineApp.AppendRow("line-a1", "tenant-a", "je-a", "acc-a1", int64(100), 2, int64(0), 2, "USD")
		lineApp.AppendRow("line-a2", "tenant-a", "je-a", "acc-a2", int64(0), 2, int64(100), 2, "USD")

		// Tenant B Entry
		entryApp.AppendRow("je-b", "tenant-b", "Tenant B memo", time.Now())
		lineApp.AppendRow("line-b1", "tenant-b", "je-b", "acc-b1", int64(500), 2, int64(0), 2, "USD")
		lineApp.AppendRow("line-b2", "tenant-b", "je-b", "acc-b2", int64(0), 2, int64(500), 2, "USD")

		if err := entryApp.Close(); err != nil {
			return err
		}
		if err := lineApp.Close(); err != nil {
			return err
		}

		if err := dtx.Commit(); err != nil {
			return err
		}
		committed = true
		return nil
	})
	if err != nil {
		t.Fatalf("failed to append data: %v", err)
	}

	// Initialize ReportingServer
	rollupEngine := domain.NewTreeRollupEngine()
	reportingServer := server.NewReportingServer(dbConn, rollupEngine, accClient)

	// Call GetTrialBalance for Tenant A
	ctxA := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "tenant-a"})
	resp, err := reportingServer.GetTrialBalance(ctxA, &pb.GetTrialBalanceRequest{
		Context: &pb.OrgContext{OrgId: "tenant-a"},
	})
	if err != nil {
		t.Fatalf("GetTrialBalance failed: %v", err)
	}

	// Verify Tenant A data has zero leak from Tenant B
	if resp.Report.TotalDebit.Amount != 100 {
		t.Errorf("expected total debit to be 100, got %d", resp.Report.TotalDebit.Amount)
	}
	if len(resp.Report.Items) != 2 {
		t.Errorf("expected 2 items, got %d", len(resp.Report.Items))
	}
	for _, item := range resp.Report.Items {
		if item.AccountName == "Cash B" || item.AccountName == "AP B" {
			t.Errorf("Security Leak: Tenant B's account %q leaked into Tenant A's report", item.AccountName)
		}
	}
}

func TestPerformanceSLA(t *testing.T) {
	dbConn, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatalf("failed to open duckdb: %v", err)
	}
	defer dbConn.Close()

	if err := rdb.SetupSchema(dbConn); err != nil {
		t.Fatalf("failed to setup schema: %v", err)
	}

	accClient := &mockAccountClient{
		accounts: []*pb.Account{
			{Id: "acc-1", OrgId: "tenant-perf", Code: "1000", Name: "Cash", Type: pb.AccountType_ACCOUNT_TYPE_ASSET},
			{Id: "acc-2", OrgId: "tenant-perf", Code: "2000", Name: "AP", Type: pb.AccountType_ACCOUNT_TYPE_LIABILITY},
		},
	}

	// Ingest 100,000 entries (200,000 lines)
	rawConn, err := dbConn.Conn(context.Background())
	if err != nil {
		t.Fatalf("failed to get connection: %v", err)
	}
	defer rawConn.Close()

	err = rawConn.Raw(func(driverConn interface{}) error {
		dc := driverConn.(driver.Conn)

		dtx, err := dc.Begin()
		if err != nil {
			return err
		}
		committed := false
		defer func() {
			if !committed {
				dtx.Rollback()
			}
		}()

		entryApp, err := duckdb.NewAppenderFromConn(dc, "", "journal_entries")
		if err != nil {
			return err
		}
		defer entryApp.Close()

		lineApp, err := duckdb.NewAppenderFromConn(dc, "", "entry_lines")
		if err != nil {
			return err
		}
		defer lineApp.Close()

		now := time.Now()
		for i := 0; i < 100000; i++ {
			jeID := fmt.Sprintf("je-%d", i)
			entryApp.AppendRow(jeID, "tenant-perf", "Performance Entry", now)
			lineApp.AppendRow(fmt.Sprintf("l-%d-1", i), "tenant-perf", jeID, "acc-1", int64(10), 2, int64(0), 2, "USD")
			lineApp.AppendRow(fmt.Sprintf("l-%d-2", i), "tenant-perf", jeID, "acc-2", int64(0), 2, int64(10), 2, "USD")
		}

		if err := entryApp.Close(); err != nil {
			return err
		}
		if err := lineApp.Close(); err != nil {
			return err
		}

		if err := dtx.Commit(); err != nil {
			return err
		}
		committed = true
		return nil
	})
	if err != nil {
		t.Fatalf("failed to append 100k entries: %v", err)
	}

	rollupEngine := domain.NewTreeRollupEngine()
	reportingServer := server.NewReportingServer(dbConn, rollupEngine, accClient)

	// Measure GetTrialBalance execution time
	start := time.Now()
	ctxPerf := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "tenant-perf"})
	_, err = reportingServer.GetTrialBalance(ctxPerf, &pb.GetTrialBalanceRequest{
		Context: &pb.OrgContext{OrgId: "tenant-perf"},
	})
	if err != nil {
		t.Fatalf("GetTrialBalance failed: %v", err)
	}
	duration := time.Since(start)

	log.Printf("SLA Performance: executed query and rollup on 100k entries in %v", duration)

	if duration > 100*time.Millisecond {
		t.Errorf("SLA violation: execution took %v, which is greater than the 100ms limit", duration)
	}
}
