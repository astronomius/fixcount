package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Persistence structs
type InvoiceRow struct {
	ID             string    `db:"id"`
	OrgID          string    `db:"org_id"`
	CustomerID     string    `db:"customer_id"`
	Status         string    `db:"status"`
	AmountUnits    int64     `db:"amount_units"`
	AmountCurrency string    `db:"amount_currency"`
	AmountScale    int32     `db:"amount_scale"`
	IssueDate      time.Time `db:"issue_date"`
	DueDate        time.Time `db:"due_date"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

type InvoiceLineRow struct {
	ID                string  `db:"id"`
	OrgID             string  `db:"org_id"`
	InvoiceID         string  `db:"invoice_id"`
	Description       string  `db:"description"`
	Quantity          float64 `db:"quantity"`
	UnitPriceUnits    int64   `db:"unit_price_units"`
	UnitPriceCurrency string  `db:"unit_price_currency"`
	UnitPriceScale    int32   `db:"unit_price_scale"`
	AmountUnits       int64   `db:"amount_units"`
	AmountCurrency    string  `db:"amount_currency"`
	AmountScale       int32   `db:"amount_scale"`
	AccountID         string  `db:"account_id"`
}

type InvoicePaymentRow struct {
	ID             string    `db:"id"`
	OrgID          string    `db:"org_id"`
	InvoiceID      string    `db:"invoice_id"`
	AmountUnits    int64     `db:"amount_units"`
	AmountCurrency string    `db:"amount_currency"`
	AmountScale    int32     `db:"amount_scale"`
	PaymentDate    time.Time `db:"payment_date"`
	JournalEntryID string    `db:"journal_entry_id"`
	CreatedAt      time.Time `db:"created_at"`
}

// InvoiceRepository encapsulates storage rules
type InvoiceRepository interface {
	CreateInvoice(ctx context.Context, invoice *pb.Invoice) (*pb.Invoice, error)
	GetInvoice(ctx context.Context, id string) (*pb.Invoice, error)
	UpdateInvoice(ctx context.Context, invoice *pb.Invoice) (*pb.Invoice, error)
	UpdateInvoiceStatus(ctx context.Context, id string, status pb.InvoiceStatus) error
	ListInvoices(ctx context.Context, status pb.InvoiceStatus) ([]*pb.Invoice, error)
	RecordPayment(ctx context.Context, invoiceID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Invoice, error)
	GetUnpaidBalance(ctx context.Context, invoiceID string) (*pb.Money, error)

	// Transaction support
	CreateInvoiceWithTx(ctx context.Context, tx *sql.Tx, invoice *pb.Invoice) (*pb.Invoice, error)
	GetInvoiceWithTx(ctx context.Context, tx *sql.Tx, id string) (*pb.Invoice, error)
	GetInvoiceForUpdateWithTx(ctx context.Context, tx *sql.Tx, id string) (*pb.Invoice, error)
	UpdateInvoiceWithTx(ctx context.Context, tx *sql.Tx, invoice *pb.Invoice) (*pb.Invoice, error)
	RecordPaymentWithTx(ctx context.Context, tx *sql.Tx, paymentID string, invoiceID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Invoice, error)
	UpdateInvoiceStatusWithTx(ctx context.Context, tx *sql.Tx, id string, status pb.InvoiceStatus) error
	GetUnpaidBalanceWithTx(ctx context.Context, tx *sql.Tx, invoiceID string) (*pb.Money, error)
	DeleteInvoiceWithTx(ctx context.Context, tx *sql.Tx, id string) error
	DeletePaymentWithTx(ctx context.Context, tx *sql.Tx, paymentID string) error
	UpdatePaymentJournalEntryID(ctx context.Context, paymentID string, journalEntryID string) error
}

type PostgresInvoiceRepository struct {
	db        *sql.DB
	txManager *authinterceptor.TransactionManager
}

func NewPostgresInvoiceRepository(db *sql.DB) InvoiceRepository {
	return &PostgresInvoiceRepository{
		db:        db,
		txManager: authinterceptor.NewTransactionManager(db),
	}
}

func getOrgID(ctx context.Context) (string, error) {
	orgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || orgID == "" {
		return "", errors.New("missing tenant context (org_id)")
	}
	return orgID, nil
}

func (r *PostgresInvoiceRepository) CreateInvoice(ctx context.Context, inv *pb.Invoice) (*pb.Invoice, error) {
	if _, err := getOrgID(ctx); err != nil {
		return nil, err
	}
	var result *pb.Invoice
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = r.CreateInvoiceWithTx(ctx, tx, inv)
		return err
	})
	return result, err
}

func (r *PostgresInvoiceRepository) CreateInvoiceWithTx(ctx context.Context, tx *sql.Tx, inv *pb.Invoice) (*pb.Invoice, error) {
	if inv == nil {
		return nil, errors.New("cannot create nil invoice")
	}

	orgID, err := getOrgID(ctx)
	if err != nil {
		return nil, err
	}
	inv.OrgId = orgID

	if inv.Id == "" {
		inv.Id = uuid.New().String()
	}

	queryHeader := `
		INSERT INTO invoices (id, org_id, customer_id, status, amount_units, amount_currency, amount_scale, issue_date, due_date, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW())
	`
	_, err = tx.ExecContext(ctx, queryHeader, inv.Id, inv.OrgId, inv.CustomerId, inv.Status.String(), inv.Amount.Amount, inv.Amount.Currency, inv.Amount.Scale, inv.IssueDate.AsTime(), inv.DueDate.AsTime())
	if err != nil {
		return nil, err
	}

	queryLine := `
		INSERT INTO invoice_lines (id, org_id, invoice_id, description, quantity, unit_price_units, unit_price_currency, unit_price_scale, amount_units, amount_currency, amount_scale, account_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NOW(), NOW())
	`
	for _, line := range inv.Lines {
		if line.Id == "" {
			line.Id = uuid.New().String()
		}
		line.InvoiceId = inv.Id
		_, err = tx.ExecContext(ctx, queryLine, line.Id, orgID, line.InvoiceId, line.Description, line.Quantity, line.UnitPrice.Amount, line.UnitPrice.Currency, line.UnitPrice.Scale, line.Amount.Amount, line.Amount.Currency, line.Amount.Scale, line.AccountId)
		if err != nil {
			return nil, err
		}
	}

	return r.GetInvoiceWithTx(ctx, tx, inv.Id)
}

func (r *PostgresInvoiceRepository) GetInvoice(ctx context.Context, id string) (*pb.Invoice, error) {
	if _, err := getOrgID(ctx); err != nil {
		return nil, err
	}
	var result *pb.Invoice
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = r.GetInvoiceWithTx(ctx, tx, id)
		return err
	})
	return result, err
}

func (r *PostgresInvoiceRepository) GetInvoiceWithTx(ctx context.Context, tx *sql.Tx, id string) (*pb.Invoice, error) {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return nil, err
	}
	var inv pb.Invoice
	var statusStr string
	var issueTime, dueTime, createdTime, updatedTime time.Time
	var amount pb.Money

	queryHeader := `
		SELECT id, org_id, customer_id, status, amount_units, amount_currency, amount_scale, issue_date, due_date, created_at, updated_at
		FROM invoices
		WHERE id = $1 AND org_id = $2
	`
	err = tx.QueryRowContext(ctx, queryHeader, id, orgID).Scan(&inv.Id, &inv.OrgId, &inv.CustomerId, &statusStr, &amount.Amount, &amount.Currency, &amount.Scale, &issueTime, &dueTime, &createdTime, &updatedTime)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("invoice not found: %s", id)
		}
		return nil, err
	}

	inv.Amount = &amount
	inv.Status = pb.InvoiceStatus(pb.InvoiceStatus_value[statusStr])
	inv.IssueDate = timestamppb.New(issueTime)
	inv.DueDate = timestamppb.New(dueTime)
	inv.CreatedAt = timestamppb.New(createdTime)
	inv.UpdatedAt = timestamppb.New(updatedTime)

	queryLines := `
		SELECT id, invoice_id, description, quantity, unit_price_units, unit_price_currency, unit_price_scale, amount_units, amount_currency, amount_scale, account_id
		FROM invoice_lines
		WHERE invoice_id = $1 AND org_id = $2
	`
	rows, err := tx.QueryContext(ctx, queryLines, id, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	inv.Lines = nil
	for rows.Next() {
		var line pb.InvoiceLine
		var unitPrice pb.Money
		var lineAmount pb.Money

		err = rows.Scan(&line.Id, &line.InvoiceId, &line.Description, &line.Quantity, &unitPrice.Amount, &unitPrice.Currency, &unitPrice.Scale, &lineAmount.Amount, &lineAmount.Currency, &lineAmount.Scale, &line.AccountId)
		if err != nil {
			return nil, err
		}
		line.UnitPrice = &unitPrice
		line.Amount = &lineAmount
		inv.Lines = append(inv.Lines, &line)
	}

	return &inv, rows.Err()
}

func (r *PostgresInvoiceRepository) GetInvoiceForUpdateWithTx(ctx context.Context, tx *sql.Tx, id string) (*pb.Invoice, error) {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return nil, err
	}
	var inv pb.Invoice
	var statusStr string
	var issueTime, dueTime, createdTime, updatedTime time.Time
	var amount pb.Money

	queryHeader := `
		SELECT id, org_id, customer_id, status, amount_units, amount_currency, amount_scale, issue_date, due_date, created_at, updated_at
		FROM invoices
		WHERE id = $1 AND org_id = $2 FOR UPDATE
	`
	err = tx.QueryRowContext(ctx, queryHeader, id, orgID).Scan(&inv.Id, &inv.OrgId, &inv.CustomerId, &statusStr, &amount.Amount, &amount.Currency, &amount.Scale, &issueTime, &dueTime, &createdTime, &updatedTime)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("invoice not found: %s", id)
		}
		return nil, err
	}

	inv.Amount = &amount
	inv.Status = pb.InvoiceStatus(pb.InvoiceStatus_value[statusStr])
	inv.IssueDate = timestamppb.New(issueTime)
	inv.DueDate = timestamppb.New(dueTime)
	inv.CreatedAt = timestamppb.New(createdTime)
	inv.UpdatedAt = timestamppb.New(updatedTime)

	queryLines := `
		SELECT id, invoice_id, description, quantity, unit_price_units, unit_price_currency, unit_price_scale, amount_units, amount_currency, amount_scale, account_id
		FROM invoice_lines
		WHERE invoice_id = $1 AND org_id = $2
	`
	rows, err := tx.QueryContext(ctx, queryLines, id, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	inv.Lines = nil
	for rows.Next() {
		var line pb.InvoiceLine
		var unitPrice pb.Money
		var lineAmount pb.Money

		err = rows.Scan(&line.Id, &line.InvoiceId, &line.Description, &line.Quantity, &unitPrice.Amount, &unitPrice.Currency, &unitPrice.Scale, &lineAmount.Amount, &lineAmount.Currency, &lineAmount.Scale, &line.AccountId)
		if err != nil {
			return nil, err
		}
		line.UnitPrice = &unitPrice
		line.Amount = &lineAmount
		inv.Lines = append(inv.Lines, &line)
	}

	return &inv, rows.Err()
}

func (r *PostgresInvoiceRepository) UpdateInvoice(ctx context.Context, inv *pb.Invoice) (*pb.Invoice, error) {
	if _, err := getOrgID(ctx); err != nil {
		return nil, err
	}
	var result *pb.Invoice
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = r.UpdateInvoiceWithTx(ctx, tx, inv)
		return err
	})
	return result, err
}

func (r *PostgresInvoiceRepository) UpdateInvoiceWithTx(ctx context.Context, tx *sql.Tx, inv *pb.Invoice) (*pb.Invoice, error) {
	if inv == nil {
		return nil, errors.New("cannot update nil invoice")
	}

	orgID, err := getOrgID(ctx)
	if err != nil {
		return nil, err
	}
	inv.OrgId = orgID

	queryHeader := `
		UPDATE invoices
		SET customer_id = $1, status = $2, amount_units = $3, amount_currency = $4, amount_scale = $5, issue_date = $6, due_date = $7, updated_at = NOW()
		WHERE id = $8 AND org_id = $9
	`
	res, err := tx.ExecContext(ctx, queryHeader, inv.CustomerId, inv.Status.String(), inv.Amount.Amount, inv.Amount.Currency, inv.Amount.Scale, inv.IssueDate.AsTime(), inv.DueDate.AsTime(), inv.Id, orgID)
	if err != nil {
		return nil, err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if rowsAffected == 0 {
		return nil, fmt.Errorf("invoice not found or policy restriction: %s", inv.Id)
	}

	// Delete existing lines
	_, err = tx.ExecContext(ctx, "DELETE FROM invoice_lines WHERE invoice_id = $1 AND org_id = $2", inv.Id, orgID)
	if err != nil {
		return nil, err
	}

	// Insert new lines
	queryLine := `
		INSERT INTO invoice_lines (id, org_id, invoice_id, description, quantity, unit_price_units, unit_price_currency, unit_price_scale, amount_units, amount_currency, amount_scale, account_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NOW(), NOW())
	`
	for _, line := range inv.Lines {
		if line.Id == "" {
			line.Id = uuid.New().String()
		}
		line.InvoiceId = inv.Id
		_, err = tx.ExecContext(ctx, queryLine, line.Id, orgID, line.InvoiceId, line.Description, line.Quantity, line.UnitPrice.Amount, line.UnitPrice.Currency, line.UnitPrice.Scale, line.Amount.Amount, line.Amount.Currency, line.Amount.Scale, line.AccountId)
		if err != nil {
			return nil, err
		}
	}

	return r.GetInvoiceWithTx(ctx, tx, inv.Id)
}

func (r *PostgresInvoiceRepository) UpdateInvoiceStatus(ctx context.Context, id string, status pb.InvoiceStatus) error {
	if _, err := getOrgID(ctx); err != nil {
		return err
	}
	return r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		return r.UpdateInvoiceStatusWithTx(ctx, tx, id, status)
	})
}

func (r *PostgresInvoiceRepository) UpdateInvoiceStatusWithTx(ctx context.Context, tx *sql.Tx, id string, status pb.InvoiceStatus) error {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return err
	}
	query := `
		UPDATE invoices
		SET status = $1, updated_at = NOW()
		WHERE id = $2 AND org_id = $3
	`
	res, err := tx.ExecContext(ctx, query, status.String(), id, orgID)
	if err != nil {
		return err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return fmt.Errorf("invoice not found or policy restriction: %s", id)
	}
	return nil
}

func (r *PostgresInvoiceRepository) ListInvoices(ctx context.Context, statusFilter pb.InvoiceStatus) ([]*pb.Invoice, error) {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return nil, err
	}

	var invoices []*pb.Invoice

	err = r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var rows *sql.Rows
		var err error

		if statusFilter == pb.InvoiceStatus_INVOICE_STATUS_UNSPECIFIED {
			query := `
				SELECT 
					i.id, i.org_id, i.customer_id, i.status, i.amount_units, i.amount_currency, i.amount_scale, i.issue_date, i.due_date, i.created_at, i.updated_at,
					l.id, l.invoice_id, l.description, l.quantity, l.unit_price_units, l.unit_price_currency, l.unit_price_scale, l.amount_units, l.amount_currency, l.amount_scale, l.account_id
				FROM invoices i
				LEFT JOIN invoice_lines l ON i.id = l.invoice_id AND i.org_id = l.org_id
				WHERE i.org_id = $1
				ORDER BY i.created_at DESC, l.created_at ASC
			`
			rows, err = tx.QueryContext(ctx, query, orgID)
		} else {
			query := `
				SELECT 
					i.id, i.org_id, i.customer_id, i.status, i.amount_units, i.amount_currency, i.amount_scale, i.issue_date, i.due_date, i.created_at, i.updated_at,
					l.id, l.invoice_id, l.description, l.quantity, l.unit_price_units, l.unit_price_currency, l.unit_price_scale, l.amount_units, l.amount_currency, l.amount_scale, l.account_id
				FROM invoices i
				LEFT JOIN invoice_lines l ON i.id = l.invoice_id AND i.org_id = l.org_id
				WHERE i.org_id = $1 AND i.status = $2
				ORDER BY i.created_at DESC, l.created_at ASC
			`
			rows, err = tx.QueryContext(ctx, query, orgID, statusFilter.String())
		}

		if err != nil {
			return err
		}
		defer rows.Close()

		invoiceMap := make(map[string]*pb.Invoice)

		for rows.Next() {
			var invID, oID, custID, statusStr string
			var amountUnits int64
			var amountCurrency string
			var amountScale int32
			var issueTime, dueTime, createdTime, updatedTime time.Time

			var lineID, lineInvoiceID, lineDesc sql.NullString
			var lineQty sql.NullFloat64
			var upUnits, lAmountUnits sql.NullInt64
			var upCurrency, lCurrency sql.NullString
			var upScale, lScale sql.NullInt32
			var lineAcctID sql.NullString

			err = rows.Scan(
				&invID, &oID, &custID, &statusStr, &amountUnits, &amountCurrency, &amountScale, &issueTime, &dueTime, &createdTime, &updatedTime,
				&lineID, &lineInvoiceID, &lineDesc, &lineQty, &upUnits, &upCurrency, &upScale, &lAmountUnits, &lCurrency, &lScale, &lineAcctID,
			)
			if err != nil {
				return err
			}

			inv, exists := invoiceMap[invID]
			if !exists {
				inv = &pb.Invoice{
					Id:         invID,
					OrgId:      oID,
					CustomerId: custID,
					Status:     pb.InvoiceStatus(pb.InvoiceStatus_value[statusStr]),
					Amount: &pb.Money{
						Amount:   amountUnits,
						Currency: amountCurrency,
						Scale:    amountScale,
					},
					IssueDate: timestamppb.New(issueTime),
					DueDate:   timestamppb.New(dueTime),
					CreatedAt: timestamppb.New(createdTime),
					UpdatedAt: timestamppb.New(updatedTime),
					Lines:     []*pb.InvoiceLine{},
				}
				invoiceMap[invID] = inv
				invoices = append(invoices, inv)
			}

			if lineID.Valid && lineID.String != "" {
				line := &pb.InvoiceLine{
					Id:        lineID.String,
					InvoiceId: lineInvoiceID.String,
					Description: lineDesc.String,
					Quantity:  lineQty.Float64,
					UnitPrice: &pb.Money{
						Amount:   upUnits.Int64,
						Currency: upCurrency.String,
						Scale:    upScale.Int32,
					},
					Amount: &pb.Money{
						Amount:   lAmountUnits.Int64,
						Currency: lCurrency.String,
						Scale:    lScale.Int32,
					},
					AccountId: lineAcctID.String,
				}
				inv.Lines = append(inv.Lines, line)
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return invoices, nil
}

func (r *PostgresInvoiceRepository) RecordPayment(ctx context.Context, invoiceID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Invoice, error) {
	if _, err := getOrgID(ctx); err != nil {
		return nil, err
	}
	var inv *pb.Invoice
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		paymentID := uuid.New().String()
		inv, err = r.RecordPaymentWithTx(ctx, tx, paymentID, invoiceID, paymentAmount, paymentDate, journalEntryID)
		return err
	})
	return inv, err
}

func (r *PostgresInvoiceRepository) RecordPaymentWithTx(ctx context.Context, tx *sql.Tx, paymentID string, invoiceID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Invoice, error) {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return nil, err
	}
	query := `
		INSERT INTO invoice_payments (id, org_id, invoice_id, amount_units, amount_currency, amount_scale, payment_date, journal_entry_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
	`
	_, err = tx.ExecContext(ctx, query, paymentID, orgID, invoiceID, paymentAmount.Amount, paymentAmount.Currency, paymentAmount.Scale, paymentDate, journalEntryID)
	if err != nil {
		return nil, err
	}

	return r.GetInvoiceWithTx(ctx, tx, invoiceID)
}

func (r *PostgresInvoiceRepository) GetUnpaidBalance(ctx context.Context, invoiceID string) (*pb.Money, error) {
	if _, err := getOrgID(ctx); err != nil {
		return nil, err
	}
	var balance *pb.Money
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		balance, err = r.GetUnpaidBalanceWithTx(ctx, tx, invoiceID)
		return err
	})
	return balance, err
}

func (r *PostgresInvoiceRepository) GetUnpaidBalanceWithTx(ctx context.Context, tx *sql.Tx, invoiceID string) (*pb.Money, error) {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return nil, err
	}
	var balance pb.Money
	var amountUnits int64
	var amountCurrency string
	var amountScale int32
	var paidUnits sql.NullInt64

	query := `
		SELECT amount_units, amount_currency, amount_scale,
			   (SELECT SUM(amount_units) FROM invoice_payments WHERE invoice_id = $1 AND org_id = $2) as paid_units
		FROM invoices
		WHERE id = $1 AND org_id = $2
	`
	err = tx.QueryRowContext(ctx, query, invoiceID, orgID).Scan(&amountUnits, &amountCurrency, &amountScale, &paidUnits)
	if err != nil {
		return nil, err
	}

	balance.Currency = amountCurrency
	balance.Scale = amountScale

	totalPaid := int64(0)
	if paidUnits.Valid {
		totalPaid = paidUnits.Int64
	}

	balance.Amount = amountUnits - totalPaid
	return &balance, nil
}

func (r *PostgresInvoiceRepository) DeleteInvoiceWithTx(ctx context.Context, tx *sql.Tx, id string) error {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM invoices WHERE id = $1 AND org_id = $2", id, orgID)
	return err
}

func (r *PostgresInvoiceRepository) DeletePaymentWithTx(ctx context.Context, tx *sql.Tx, paymentID string) error {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM invoice_payments WHERE id = $1 AND org_id = $2", paymentID, orgID)
	return err
}

func (r *PostgresInvoiceRepository) UpdatePaymentJournalEntryID(ctx context.Context, paymentID string, journalEntryID string) error {
	orgID, err := getOrgID(ctx)
	if err != nil {
		return err
	}
	return r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE invoice_payments SET journal_entry_id = $1 WHERE id = $2 AND org_id = $3", journalEntryID, paymentID, orgID)
		return err
	})
}
