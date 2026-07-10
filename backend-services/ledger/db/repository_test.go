package db

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func runMigrations(t *testing.T, db *sql.DB) {
	t.Helper()

	// 1. Run Down migrations first to ensure clean state
	down3, err := os.ReadFile("migrations/000003_add_pagination_index.down.sql")
	if err == nil {
		_, err = db.Exec(string(down3))
		if err != nil {
			t.Logf("Warning: down migration 3 failed: %v", err)
		}
	} else {
		t.Logf("Warning: failed to read down migration 3: %v", err)
	}

	down2, err := os.ReadFile("migrations/000002_create_entry_lines.down.sql")
	if err != nil {
		t.Fatalf("failed to read down migration 2: %v", err)
	}
	_, err = db.Exec(string(down2))
	if err != nil {
		t.Logf("Warning: down migration 2 failed: %v", err)
	}

	down1, err := os.ReadFile("migrations/000001_create_journal_entries.down.sql")
	if err != nil {
		t.Fatalf("failed to read down migration 1: %v", err)
	}
	_, err = db.Exec(string(down1))
	if err != nil {
		t.Logf("Warning: down migration 1 failed: %v", err)
	}

	// 2. Run Up migration 1
	up1, err := os.ReadFile("migrations/000001_create_journal_entries.up.sql")
	if err != nil {
		t.Fatalf("failed to read up migration 1: %v", err)
	}
	_, err = db.Exec(string(up1))
	if err != nil {
		t.Fatalf("failed to run up migration 1: %v", err)
	}

	// 3. Run Up migration 2
	up2, err := os.ReadFile("migrations/000002_create_entry_lines.up.sql")
	if err != nil {
		t.Fatalf("failed to read up migration 2: %v", err)
	}
	_, err = db.Exec(string(up2))
	if err != nil {
		t.Fatalf("failed to run up migration 2: %v", err)
	}

	// 4. Run Up migration 3
	up3, err := os.ReadFile("migrations/000003_add_pagination_index.up.sql")
	if err != nil {
		t.Fatalf("failed to read up migration 3: %v", err)
	}
	_, err = db.Exec(string(up3))
	if err != nil {
		t.Fatalf("failed to run up migration 3: %v", err)
	}
}

func TestPostgresLedgerRepository_ACIDRollback(t *testing.T) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "host=localhost port=5432 user=ledger_svc_user password=ledger_secure_password dbname=accounting_ledger sslmode=disable"
	}

	dbConn, err := sql.Open("postgres", connStr)
	if err != nil {
		t.Fatalf("failed to connect to database: %v", err)
	}
	defer dbConn.Close()

	// Ensure database connection is alive; skip if database is not running (e.g. unit test mode without docker)
	if err := dbConn.Ping(); err != nil {
		t.Skipf("database is not available: %v. Skipping integration test.", err)
	}

	// Run migrations
	runMigrations(t, dbConn)

	repo := NewPostgresLedgerRepository(dbConn)
	ctx := context.Background()

	// Create an invalid entry: violates chk_single_leg since the first line has both debit and credit amount
	invalidEntry := &pb.JournalEntry{
		Id:    "entry-acid-fail",
		OrgId: "test-org-acid",
		Date:  timestamppb.New(time.Now()),
		Memo:  "This transaction should fail and rollback completely",
		Lines: []*pb.EntryLine{
			{
				AccountId: "acc-1",
				Debit: &pb.Money{
					Amount:   100,
					Currency: "USD",
					Scale:    2,
				},
				Credit: &pb.Money{
					Amount:   100, // Violates the chk_single_leg check constraint!
					Currency: "USD",
					Scale:    2,
				},
			},
			{
				AccountId: "acc-2",
				Credit: &pb.Money{
					Amount:   100,
					Currency: "USD",
					Scale:    2,
				},
			},
		},
	}

	err = repo.SaveJournalEntry(ctx, invalidEntry)
	if err == nil {
		t.Fatal("expected error due to chk_single_leg check constraint violation, but got nil")
	}

	// Verify that the journal entry header was NOT saved (rolled back)
	var count int
	err = dbConn.QueryRow("SELECT COUNT(*) FROM journal_entries WHERE id = $1", "entry-acid-fail").Scan(&count)
	if err != nil {
		t.Fatalf("failed to check journal_entries table: %v", err)
	}

	if count != 0 {
		t.Errorf("expected journal entry header to be rolled back, but found it in the database (count = %d)", count)
	}
}

func TestPostgresLedgerRepository_SuccessAndStream(t *testing.T) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "host=localhost port=5432 user=ledger_svc_user password=ledger_secure_password dbname=accounting_ledger sslmode=disable"
	}

	dbConn, err := sql.Open("postgres", connStr)
	if err != nil {
		t.Fatalf("failed to connect to database: %v", err)
	}
	defer dbConn.Close()

	if err := dbConn.Ping(); err != nil {
		t.Skipf("database is not available: %v. Skipping integration test.", err)
	}

	// Run migrations to ensure clean database state for this test as well
	runMigrations(t, dbConn)

	repo := NewPostgresLedgerRepository(dbConn)
	ctx := context.Background()

	entry1 := &pb.JournalEntry{
		Id:    "entry-success-1",
		OrgId: "test-org-success",
		Date:  timestamppb.New(time.Now()),
		Memo:  "Success 1",
		Lines: []*pb.EntryLine{
			{
				AccountId: "acc-debit-1",
				Debit: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
			},
			{
				AccountId: "acc-credit-1",
				Credit: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
			},
		},
	}

	entry2 := &pb.JournalEntry{
		Id:    "entry-success-2",
		OrgId: "test-org-success",
		Date:  timestamppb.New(time.Now()),
		Memo:  "Success 2",
		Lines: []*pb.EntryLine{
			{
				AccountId: "acc-debit-2",
				Debit: &pb.Money{
					Amount:   300,
					Currency: "USD",
					Scale:    2,
				},
			},
			{
				AccountId: "acc-credit-2",
				Credit: &pb.Money{
					Amount:   300,
					Currency: "USD",
					Scale:    2,
				},
			},
		},
	}

	// Save entry1
	err = repo.SaveJournalEntry(ctx, entry1)
	if err != nil {
		t.Fatalf("failed to save entry1: %v", err)
	}

	// Sleep slightly to guarantee distinct created_at timestamps if database resolves them quickly
	time.Sleep(10 * time.Millisecond)

	// Save entry2
	err = repo.SaveJournalEntry(ctx, entry2)
	if err != nil {
		t.Fatalf("failed to save entry2: %v", err)
	}

	// Retrieve entry1
	retrieved, err := repo.GetJournalEntry(ctx, "test-org-success", "entry-success-1")
	if err != nil {
		t.Fatalf("failed to get entry1: %v", err)
	}
	if retrieved == nil {
		t.Fatal("entry1 not found")
	}
	if retrieved.Memo != "Success 1" {
		t.Errorf("expected Memo 'Success 1', got '%s'", retrieved.Memo)
	}
	if len(retrieved.Lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(retrieved.Lines))
	}

	// Stream entries starting from empty (all)
	outChan, errChan, err := repo.StreamJournalEntries(ctx, "test-org-success", "")
	if err != nil {
		t.Fatalf("failed to start stream: %v", err)
	}

	var streamed []*pb.JournalEntry
	for entry := range outChan {
		streamed = append(streamed, entry)
	}
	if err := <-errChan; err != nil {
		t.Fatalf("error during streaming: %v", err)
	}

	if len(streamed) != 2 {
		t.Errorf("expected 2 streamed entries, got %d", len(streamed))
	}

	// Stream entries starting after entry-success-1
	outChan, errChan, err = repo.StreamJournalEntries(ctx, "test-org-success", "entry-success-1")
	if err != nil {
		t.Fatalf("failed to start stream after entry-success-1: %v", err)
	}

	streamed = nil
	for entry := range outChan {
		streamed = append(streamed, entry)
	}
	if err := <-errChan; err != nil {
		t.Fatalf("error during streaming after entry-success-1: %v", err)
	}

	if len(streamed) != 1 {
		t.Errorf("expected 1 streamed entry after entry-success-1, got %d", len(streamed))
	} else if streamed[0].Id != "entry-success-2" {
		t.Errorf("expected entry-success-2, got %s", streamed[0].Id)
	}
}
