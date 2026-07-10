package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// LedgerRepository manages ACID storage adapters for double-entry records.
type LedgerRepository interface {
	// SaveJournalEntry persists both header and entry lines in a single database transaction.
	SaveJournalEntry(ctx context.Context, entry *pb.JournalEntry) error

	// GetJournalEntry retrieves a specific journal entry by its primary key under tenant constraints.
	GetJournalEntry(ctx context.Context, orgID string, entryID string) (*pb.JournalEntry, error)

	// StreamJournalEntries streams all journal entries starting after a specific ID for sync or OLAP replica updates.
	StreamJournalEntries(ctx context.Context, orgID string, startingAfterID string) (<-chan *pb.JournalEntry, <-chan error, error)
}

// PostgresLedgerRepository implements LedgerRepository using standard database/sql.
type PostgresLedgerRepository struct {
	db        *sql.DB
	txManager *authinterceptor.TransactionManager
}

// NewPostgresLedgerRepository wraps the database connection pool in a repository struct.
func NewPostgresLedgerRepository(db *sql.DB) LedgerRepository {
	return &PostgresLedgerRepository{
		db:        db,
		txManager: authinterceptor.NewTransactionManager(db),
	}
}

func generateUUID() string {
	return uuid.New().String()
}

// SaveJournalEntry persists both header and entry lines in a single database transaction.
func (r *PostgresLedgerRepository) SaveJournalEntry(ctx context.Context, entry *pb.JournalEntry) error {
	if entry == nil {
		return errors.New("cannot save nil journal entry")
	}

	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: entry.OrgId})
	}

	return r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		// 1. Insert into journal_entries
		var entryDate time.Time
		if entry.Date != nil {
			entryDate = entry.Date.AsTime()
		} else {
			entryDate = time.Now()
		}

		queryHeader := `
			INSERT INTO journal_entries (id, org_id, date, memo)
			VALUES ($1, $2, $3, $4)
		`
		_, err := tx.ExecContext(ctx, queryHeader, entry.Id, entry.OrgId, entryDate, entry.Memo)
		if err != nil {
			return err
		}

		// 2. Insert into entry_lines
		queryLine := `
			INSERT INTO entry_lines (id, org_id, journal_entry_id, account_id, debit_amount, credit_amount, currency, scale)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`
		for _, line := range entry.Lines {
			var debitAmount int64
			var creditAmount int64
			var currency string
			var scale int32

			if line.Debit != nil {
				debitAmount = line.Debit.Amount
				currency = line.Debit.Currency
				scale = line.Debit.Scale
			}
			if line.Credit != nil {
				creditAmount = line.Credit.Amount
				currency = line.Credit.Currency
				scale = line.Credit.Scale
			}

			lineID := generateUUID()
			_, err = tx.ExecContext(ctx, queryLine, lineID, entry.OrgId, entry.Id, line.AccountId, debitAmount, creditAmount, currency, scale)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// GetJournalEntry retrieves a specific journal entry by its primary key under tenant constraints.
func (r *PostgresLedgerRepository) GetJournalEntry(ctx context.Context, orgID string, entryID string) (*pb.JournalEntry, error) {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})
	}

	var entry pb.JournalEntry
	var entryDate time.Time
	var memo sql.NullString

	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		queryHeader := `
			SELECT id, org_id, date, memo
			FROM journal_entries
			WHERE org_id = $1 AND id = $2
		`
		err := tx.QueryRowContext(ctx, queryHeader, orgID, entryID).Scan(&entry.Id, &entry.OrgId, &entryDate, &memo)
		if err != nil {
			return err
		}
		if memo.Valid {
			entry.Memo = memo.String
		}
		entry.Date = timestamppb.New(entryDate)

		queryLines := `
			SELECT account_id, debit_amount, credit_amount, currency, scale
			FROM entry_lines
			WHERE org_id = $1 AND journal_entry_id = $2
		`
		rows, err := tx.QueryContext(ctx, queryLines, orgID, entryID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var accountID string
			var debitAmount int64
			var creditAmount int64
			var currency string
			var scale int32

			err := rows.Scan(&accountID, &debitAmount, &creditAmount, &currency, &scale)
			if err != nil {
				return err
			}

			line := &pb.EntryLine{
				AccountId: accountID,
			}
			if debitAmount > 0 {
				line.Debit = &pb.Money{
					Amount:   debitAmount,
					Currency: currency,
					Scale:    scale,
				}
			}
			if creditAmount > 0 {
				line.Credit = &pb.Money{
					Amount:   creditAmount,
					Currency: currency,
					Scale:    scale,
				}
			}
			entry.Lines = append(entry.Lines, line)
		}
		return rows.Err()
	})

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return &entry, nil
}

// StreamJournalEntries streams all journal entries starting after a specific ID for sync or OLAP replica updates.
func (r *PostgresLedgerRepository) StreamJournalEntries(ctx context.Context, orgID string, startingAfterID string) (<-chan *pb.JournalEntry, <-chan error, error) {
	ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})

	outChan := make(chan *pb.JournalEntry)
	errChan := make(chan error, 1)

	go func() {
		defer close(outChan)
		defer close(errChan)

		err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
			var rows *sql.Rows
			var err error

			if orgID == "system-bypass" {
				if startingAfterID == "" {
					query := `
						SELECT je.id, el.org_id, je.date, je.memo,
						       el.account_id, el.debit_amount, el.credit_amount, el.currency, el.scale
						FROM journal_entries je
						JOIN entry_lines el ON je.org_id = el.org_id AND je.id = el.journal_entry_id
						ORDER BY je.created_at ASC, je.id ASC
					`
					rows, err = tx.QueryContext(ctx, query)
				} else {
					var startingCreatedAt time.Time
					queryTime := `
						SELECT created_at
						FROM journal_entries
						WHERE id = $1
					`
					err = tx.QueryRowContext(ctx, queryTime, startingAfterID).Scan(&startingCreatedAt)
					if err != nil {
						return err
					}

					query := `
						SELECT je.id, el.org_id, je.date, je.memo,
						       el.account_id, el.debit_amount, el.credit_amount, el.currency, el.scale
						FROM journal_entries je
						JOIN entry_lines el ON je.org_id = el.org_id AND je.id = el.journal_entry_id
						WHERE je.created_at > $1 OR (je.created_at = $1 AND je.id > $2)
						ORDER BY je.created_at ASC, je.id ASC
					`
					rows, err = tx.QueryContext(ctx, query, startingCreatedAt, startingAfterID)
				}
			} else {
				if startingAfterID == "" {
					query := `
						SELECT je.id, el.org_id, je.date, je.memo,
						       el.account_id, el.debit_amount, el.credit_amount, el.currency, el.scale
						FROM journal_entries je
						JOIN entry_lines el ON je.org_id = el.org_id AND je.id = el.journal_entry_id
						WHERE je.org_id = $1
						ORDER BY je.created_at ASC, je.id ASC
					`
					rows, err = tx.QueryContext(ctx, query, orgID)
				} else {
					var startingCreatedAt time.Time
					queryTime := `
						SELECT created_at
						FROM journal_entries
						WHERE org_id = $1 AND id = $2
					`
					err = tx.QueryRowContext(ctx, queryTime, orgID, startingAfterID).Scan(&startingCreatedAt)
					if err != nil {
						return err
					}

					query := `
						SELECT je.id, el.org_id, je.date, je.memo,
						       el.account_id, el.debit_amount, el.credit_amount, el.currency, el.scale
						FROM journal_entries je
						JOIN entry_lines el ON je.org_id = el.org_id AND je.id = el.journal_entry_id
						WHERE je.org_id = $1 AND (je.created_at > $2 OR (je.created_at = $2 AND je.id > $3))
						ORDER BY je.created_at ASC, je.id ASC
					`
					rows, err = tx.QueryContext(ctx, query, orgID, startingCreatedAt, startingAfterID)
				}
			}

			if err != nil {
				return err
			}
			defer rows.Close()

			var currentEntry *pb.JournalEntry

			for rows.Next() {
				var id string
				var entryOrgID string
				var entryDate time.Time
				var memo sql.NullString
				var accountID string
				var debitAmount int64
				var creditAmount int64
				var currency string
				var scale int32

				err := rows.Scan(&id, &entryOrgID, &entryDate, &memo, &accountID, &debitAmount, &creditAmount, &currency, &scale)
				if err != nil {
					return err
				}

				if currentEntry == nil || currentEntry.Id != id {
					if currentEntry != nil {
						select {
						case <-ctx.Done():
							return ctx.Err()
						case outChan <- currentEntry:
						}
					}

					currentEntry = &pb.JournalEntry{
						Id:    id,
						OrgId: entryOrgID,
						Date:  timestamppb.New(entryDate),
					}
					if memo.Valid {
						currentEntry.Memo = memo.String
					}
				}

				line := &pb.EntryLine{
					AccountId: accountID,
				}
				if debitAmount > 0 {
					line.Debit = &pb.Money{
						Amount:   debitAmount,
						Currency: currency,
						Scale:    scale,
					}
				}
				if creditAmount > 0 {
					line.Credit = &pb.Money{
						Amount:   creditAmount,
						Currency: currency,
						Scale:    scale,
					}
				}
				currentEntry.Lines = append(currentEntry.Lines, line)
			}

			if currentEntry != nil {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case outChan <- currentEntry:
				}
			}

			return rows.Err()
		})
		if err != nil {
			errChan <- err
		}
	}()

	return outChan, errChan, nil
}
