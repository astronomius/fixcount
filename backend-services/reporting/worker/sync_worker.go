package worker

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"log"
	"os"
	"time"

	duckdb "github.com/marcboeker/go-duckdb"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

// SyncWorkerConfig holds configuration parameters for the sync worker.
type SyncWorkerConfig struct {
	OrgID             string        // The organization context for this worker
	LedgerServiceAddr string        // gRPC endpoint for ledger-service
	BatchSize         int           // Maximum records buffered before writing
	FlushInterval     time.Duration // Maximum duration to hold uncommitted buffer
	RetryInitialDelay time.Duration // Reconnection exponential backoff start
	RetryMaxDelay     time.Duration // Reconnection backoff limit
}

// SyncWorker implements the background daemon that replicates ledger events.
type SyncWorker struct {
	db           *sql.DB
	ledgerClient pb.LedgerServiceClient
	config       SyncWorkerConfig
}

// Checkpoint represents the current synchronization progress read from DuckDB.
type Checkpoint struct {
	LastID       string    // ID of the last processed journal entry
	LastPostedAt time.Time // posted_at timestamp of the last processed entry
}

// NewSyncWorker initializes a SyncWorker.
func NewSyncWorker(db *sql.DB, config SyncWorkerConfig) *SyncWorker {
	return &SyncWorker{
		db:     db,
		config: config,
	}
}

// GetLatestCheckpoint retrieves the latest checkpoint from DuckDB.
func (w *SyncWorker) GetLatestCheckpoint(ctx context.Context) (string, error) {
	var lastID string
	var query string
	var row *sql.Row

	if w.config.OrgID != "" {
		query = "SELECT id FROM journal_entries WHERE org_id = ? ORDER BY posted_at DESC, id DESC LIMIT 1"
		row = w.db.QueryRowContext(ctx, query, w.config.OrgID)
	} else {
		query = "SELECT id FROM journal_entries ORDER BY posted_at DESC, id DESC LIMIT 1"
		row = w.db.QueryRowContext(ctx, query)
	}

	err := row.Scan(&lastID)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return lastID, nil
}

// Start runs the subscription worker loop with exponential backoff retry.
func (w *SyncWorker) Start(ctx context.Context) {
	retryDelay := w.config.RetryInitialDelay
	if retryDelay == 0 {
		retryDelay = 500 * time.Millisecond
	}
	maxDelay := w.config.RetryMaxDelay
	if maxDelay == 0 {
		maxDelay = 10 * time.Second
	}

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		log.Printf("SyncWorker starting subscription connecting to %s...", w.config.LedgerServiceAddr)
		err := w.runSubscription(ctx)
		if err != nil {
			log.Printf("SyncWorker subscription ended with error: %v. Retrying in %v...", err, retryDelay)
			select {
			case <-ctx.Done():
				return
			case <-time.After(retryDelay):
			}
			retryDelay *= 2
			if retryDelay > maxDelay {
				retryDelay = maxDelay
			}
		} else {
			retryDelay = w.config.RetryInitialDelay
			if retryDelay == 0 {
				retryDelay = 500 * time.Millisecond
			}
			log.Printf("SyncWorker subscription closed normally. Reconnecting...")
		}
	}
}

func (w *SyncWorker) runSubscription(ctx context.Context) error {
	conn, err := grpc.NewClient(w.config.LedgerServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("failed to dial ledger service: %w", err)
	}
	defer conn.Close()

	w.ledgerClient = pb.NewLedgerServiceClient(conn)

	startingAfterID, err := w.GetLatestCheckpoint(ctx)
	if err != nil {
		return fmt.Errorf("failed to get latest checkpoint: %w", err)
	}
	log.Printf("SyncWorker checkpoint loaded. Starting after ID: %q", startingAfterID)

	token := os.Getenv("SERVICE_TOKEN")
	if token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "x-service-token", token)
	}

	stream, err := w.ledgerClient.WatchJournalEntries(ctx, &pb.WatchJournalEntriesRequest{
		Context: &pb.OrgContext{
			OrgId: w.config.OrgID,
		},
		StartingAfterId: startingAfterID,
	})
	if err != nil {
		return fmt.Errorf("failed to watch journal entries: %w", err)
	}

	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type recvResult struct {
		res *pb.WatchJournalEntriesResponse
		err error
	}
	ch := make(chan recvResult, 1)

	go func() {
		for {
			res, err := stream.Recv()
			select {
			case ch <- recvResult{res: res, err: err}:
			case <-subCtx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	var batch []*pb.JournalEntry
	flushTimer := time.NewTimer(w.config.FlushInterval)
	defer flushTimer.Stop()

	for {
		select {
		case <-ctx.Done():
			if len(batch) > 0 {
				if err := w.AppendBatch(ctx, batch); err != nil {
					log.Printf("Error flushing final batch on shutdown: %v", err)
				}
			}
			return ctx.Err()

		case <-flushTimer.C:
			if len(batch) > 0 {
				if err := w.AppendBatch(ctx, batch); err != nil {
					return fmt.Errorf("failed to flush batch on timer: %w", err)
				}
				batch = nil
			}
			flushTimer.Reset(w.config.FlushInterval)

		case result := <-ch:
			if result.err != nil {
				if len(batch) > 0 {
					if flushErr := w.AppendBatch(ctx, batch); flushErr != nil {
						log.Printf("Failed to flush batch on stream error: %v", flushErr)
					}
				}
				return fmt.Errorf("stream recv error: %w", result.err)
			}

			log.Printf("SyncWorker received entry ID: %s, Org: %s", result.res.GetEntry().GetId(), result.res.GetEntry().GetOrgId())
			batch = append(batch, result.res.GetEntry())
			if len(batch) >= w.config.BatchSize {
				if err := w.AppendBatch(ctx, batch); err != nil {
					return fmt.Errorf("failed to flush batch on limit: %w", err)
				}
				batch = nil
				if !flushTimer.Stop() {
					select {
					case <-flushTimer.C:
					default:
					}
				}
				flushTimer.Reset(w.config.FlushInterval)
			}
		}
	}
}

// AppendBatch writes a buffered batch of journal entries and lines within a single database transaction.
func (w *SyncWorker) AppendBatch(ctx context.Context, entries []*pb.JournalEntry) error {
	log.Printf("SyncWorker: flushing batch of %d entries to DuckDB", len(entries))
	if len(entries) == 0 {
		return nil
	}

	rawConn, err := w.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer rawConn.Close()

	err = rawConn.Raw(func(driverConn interface{}) error {
		dc, ok := driverConn.(driver.Conn)
		if !ok {
			return fmt.Errorf("expected driver.Conn, got %T", driverConn)
		}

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

		// 1. Append all journal entry headers sequentially
		err = func() error {
			entryAppender, err := duckdb.NewAppenderFromConn(dc, "", "journal_entries")
			if err != nil {
				return fmt.Errorf("failed to create journal_entries appender: %w", err)
			}
			defer entryAppender.Close()

			for _, entry := range entries {
				postedAt := time.Now()
				if entry.Date != nil {
					postedAt = entry.Date.AsTime()
				}
				err = entryAppender.AppendRow(
					entry.Id,
					entry.OrgId,
					entry.Memo,
					postedAt,
				)
				if err != nil {
					return fmt.Errorf("failed to append journal entry row: %w", err)
				}
			}
			return nil
		}()
		if err != nil {
			return err
		}

		// 2. Append all entry lines sequentially
		err = func() error {
			lineAppender, err := duckdb.NewAppenderFromConn(dc, "", "entry_lines")
			if err != nil {
				return fmt.Errorf("failed to create entry_lines appender: %w", err)
			}
			defer lineAppender.Close()

			for _, entry := range entries {
				for idx, line := range entry.Lines {
					var debitUnits, creditUnits int64
					var debitScale, creditScale int32
					var currency string

					if line.Debit != nil {
						debitUnits = line.Debit.Amount
						debitScale = line.Debit.Scale
						currency = line.Debit.Currency
					}
					if line.Credit != nil {
						creditUnits = line.Credit.Amount
						creditScale = line.Credit.Scale
						currency = line.Credit.Currency
					}
					if line.Debit == nil && line.Credit != nil {
						debitScale = creditScale
					} else if line.Credit == nil && line.Debit != nil {
						creditScale = debitScale
					}

					lineID := fmt.Sprintf("%s_%d", entry.Id, idx)
					err = lineAppender.AppendRow(
						lineID,
						entry.OrgId,
						entry.Id,
						line.AccountId,
						debitUnits,
						debitScale,
						creditUnits,
						creditScale,
						currency,
					)
					if err != nil {
						return fmt.Errorf("failed to append entry line row: %w", err)
					}
				}
			}
			return nil
		}()
		if err != nil {
			return err
		}

		if err := dtx.Commit(); err != nil {
			return fmt.Errorf("failed to commit transaction: %w", err)
		}
		committed = true
		return nil
	})
	return err
}
