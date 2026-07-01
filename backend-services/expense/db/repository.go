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
type BillRow struct {
	ID             string    `db:"id"`
	OrgID          string    `db:"org_id"`
	VendorID       string    `db:"vendor_id"`
	Status         string    `db:"status"`
	AmountUnits    int64     `db:"amount_units"`
	AmountCurrency string    `db:"amount_currency"`
	AmountScale    int32     `db:"amount_scale"`
	BillDate       time.Time `db:"bill_date"`
	DueDate        time.Time `db:"due_date"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

type BillLineRow struct {
	ID                string  `db:"id"`
	OrgID             string  `db:"org_id"`
	BillID            string  `db:"bill_id"`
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

type BillPaymentRow struct {
	ID             string    `db:"id"`
	OrgID          string    `db:"org_id"`
	BillID         string    `db:"bill_id"`
	AmountUnits    int64     `db:"amount_units"`
	AmountCurrency string    `db:"amount_currency"`
	AmountScale    int32     `db:"amount_scale"`
	PaymentDate    time.Time `db:"payment_date"`
	JournalEntryID string    `db:"journal_entry_id"`
	CreatedAt      time.Time `db:"created_at"`
}

// BillRepository encapsulates storage rules
type BillRepository interface {
	CreateBill(ctx context.Context, bill *pb.Bill) (*pb.Bill, error)
	GetBill(ctx context.Context, id string) (*pb.Bill, error)
	UpdateBill(ctx context.Context, bill *pb.Bill) (*pb.Bill, error)
	UpdateBillStatus(ctx context.Context, id string, status pb.BillStatus) error
	ListBills(ctx context.Context, status pb.BillStatus) ([]*pb.Bill, error)
	RecordPayment(ctx context.Context, billID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Bill, error)
	GetUnpaidBalance(ctx context.Context, billID string) (*pb.Money, error)

	// Transaction support
	CreateBillWithTx(ctx context.Context, tx *sql.Tx, bill *pb.Bill) (*pb.Bill, error)
	GetBillWithTx(ctx context.Context, tx *sql.Tx, id string) (*pb.Bill, error)
	GetBillForUpdateWithTx(ctx context.Context, tx *sql.Tx, id string) (*pb.Bill, error)
	UpdateBillWithTx(ctx context.Context, tx *sql.Tx, bill *pb.Bill) (*pb.Bill, error)
	RecordPaymentWithTx(ctx context.Context, tx *sql.Tx, paymentID string, billID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Bill, error)
	UpdateBillStatusWithTx(ctx context.Context, tx *sql.Tx, id string, status pb.BillStatus) error
	GetUnpaidBalanceWithTx(ctx context.Context, tx *sql.Tx, billID string) (*pb.Money, error)
	DeleteBillWithTx(ctx context.Context, tx *sql.Tx, id string) error
	DeletePaymentWithTx(ctx context.Context, tx *sql.Tx, paymentID string) error
	UpdatePaymentJournalEntryID(ctx context.Context, paymentID string, journalEntryID string) error
}

type PostgresBillRepository struct {
	db        *sql.DB
	txManager *authinterceptor.TransactionManager
}

func NewPostgresBillRepository(db *sql.DB) BillRepository {
	return &PostgresBillRepository{
		db:        db,
		txManager: authinterceptor.NewTransactionManager(db),
	}
}

func getBillOrgID(ctx context.Context) (string, error) {
	orgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || orgID == "" {
		return "", errors.New("missing tenant context (org_id)")
	}
	return orgID, nil
}

func (r *PostgresBillRepository) CreateBill(ctx context.Context, bill *pb.Bill) (*pb.Bill, error) {
	if _, err := getBillOrgID(ctx); err != nil {
		return nil, err
	}
	var result *pb.Bill
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = r.CreateBillWithTx(ctx, tx, bill)
		return err
	})
	return result, err
}

func (r *PostgresBillRepository) CreateBillWithTx(ctx context.Context, tx *sql.Tx, bill *pb.Bill) (*pb.Bill, error) {
	if bill == nil {
		return nil, errors.New("cannot create nil bill")
	}

	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return nil, err
	}
	bill.OrgId = orgID

	if bill.Id == "" {
		bill.Id = uuid.New().String()
	}

	queryHeader := `
		INSERT INTO bills (id, org_id, vendor_id, status, amount_units, amount_currency, amount_scale, bill_date, due_date, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW())
	`
	_, err = tx.ExecContext(ctx, queryHeader, bill.Id, bill.OrgId, bill.VendorId, bill.Status.String(), bill.Amount.Amount, bill.Amount.Currency, bill.Amount.Scale, bill.BillDate.AsTime(), bill.DueDate.AsTime())
	if err != nil {
		return nil, err
	}

	queryLine := `
		INSERT INTO bill_lines (id, org_id, bill_id, description, quantity, unit_price_units, unit_price_currency, unit_price_scale, amount_units, amount_currency, amount_scale, account_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NOW(), NOW())
	`
	for _, line := range bill.Lines {
		if line.Id == "" {
			line.Id = uuid.New().String()
		}
		line.BillId = bill.Id
		_, err = tx.ExecContext(ctx, queryLine, line.Id, orgID, line.BillId, line.Description, line.Quantity, line.UnitPrice.Amount, line.UnitPrice.Currency, line.UnitPrice.Scale, line.Amount.Amount, line.Amount.Currency, line.Amount.Scale, line.AccountId)
		if err != nil {
			return nil, err
		}
	}

	return r.GetBillWithTx(ctx, tx, bill.Id)
}

func (r *PostgresBillRepository) GetBill(ctx context.Context, id string) (*pb.Bill, error) {
	if _, err := getBillOrgID(ctx); err != nil {
		return nil, err
	}
	var result *pb.Bill
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = r.GetBillWithTx(ctx, tx, id)
		return err
	})
	return result, err
}

func (r *PostgresBillRepository) GetBillWithTx(ctx context.Context, tx *sql.Tx, id string) (*pb.Bill, error) {
	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return nil, err
	}
	var bill pb.Bill
	var statusStr string
	var billTime, dueTime, createdTime, updatedTime time.Time
	var amount pb.Money

	queryHeader := `
		SELECT id, org_id, vendor_id, status, amount_units, amount_currency, amount_scale, bill_date, due_date, created_at, updated_at
		FROM bills
		WHERE id = $1 AND org_id = $2
	`
	err = tx.QueryRowContext(ctx, queryHeader, id, orgID).Scan(&bill.Id, &bill.OrgId, &bill.VendorId, &statusStr, &amount.Amount, &amount.Currency, &amount.Scale, &billTime, &dueTime, &createdTime, &updatedTime)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("bill not found: %s", id)
		}
		return nil, err
	}

	bill.Amount = &amount
	bill.Status = pb.BillStatus(pb.BillStatus_value[statusStr])
	bill.BillDate = timestamppb.New(billTime)
	bill.DueDate = timestamppb.New(dueTime)
	bill.CreatedAt = timestamppb.New(createdTime)
	bill.UpdatedAt = timestamppb.New(updatedTime)

	queryLines := `
		SELECT id, bill_id, description, quantity, unit_price_units, unit_price_currency, unit_price_scale, amount_units, amount_currency, amount_scale, account_id
		FROM bill_lines
		WHERE bill_id = $1 AND org_id = $2
	`
	rows, err := tx.QueryContext(ctx, queryLines, id, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bill.Lines = nil
	for rows.Next() {
		var line pb.BillLine
		var unitPrice pb.Money
		var lineAmount pb.Money

		err = rows.Scan(&line.Id, &line.BillId, &line.Description, &line.Quantity, &unitPrice.Amount, &unitPrice.Currency, &unitPrice.Scale, &lineAmount.Amount, &lineAmount.Currency, &lineAmount.Scale, &line.AccountId)
		if err != nil {
			return nil, err
		}
		line.UnitPrice = &unitPrice
		line.Amount = &lineAmount
		bill.Lines = append(bill.Lines, &line)
	}

	return &bill, rows.Err()
}

func (r *PostgresBillRepository) GetBillForUpdateWithTx(ctx context.Context, tx *sql.Tx, id string) (*pb.Bill, error) {
	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return nil, err
	}
	var bill pb.Bill
	var statusStr string
	var billTime, dueTime, createdTime, updatedTime time.Time
	var amount pb.Money

	queryHeader := `
		SELECT id, org_id, vendor_id, status, amount_units, amount_currency, amount_scale, bill_date, due_date, created_at, updated_at
		FROM bills
		WHERE id = $1 AND org_id = $2 FOR UPDATE
	`
	err = tx.QueryRowContext(ctx, queryHeader, id, orgID).Scan(&bill.Id, &bill.OrgId, &bill.VendorId, &statusStr, &amount.Amount, &amount.Currency, &amount.Scale, &billTime, &dueTime, &createdTime, &updatedTime)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("bill not found: %s", id)
		}
		return nil, err
	}

	bill.Amount = &amount
	bill.Status = pb.BillStatus(pb.BillStatus_value[statusStr])
	bill.BillDate = timestamppb.New(billTime)
	bill.DueDate = timestamppb.New(dueTime)
	bill.CreatedAt = timestamppb.New(createdTime)
	bill.UpdatedAt = timestamppb.New(updatedTime)

	queryLines := `
		SELECT id, bill_id, description, quantity, unit_price_units, unit_price_currency, unit_price_scale, amount_units, amount_currency, amount_scale, account_id
		FROM bill_lines
		WHERE bill_id = $1 AND org_id = $2
	`
	rows, err := tx.QueryContext(ctx, queryLines, id, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bill.Lines = nil
	for rows.Next() {
		var line pb.BillLine
		var unitPrice pb.Money
		var lineAmount pb.Money

		err = rows.Scan(&line.Id, &line.BillId, &line.Description, &line.Quantity, &unitPrice.Amount, &unitPrice.Currency, &unitPrice.Scale, &lineAmount.Amount, &lineAmount.Currency, &lineAmount.Scale, &line.AccountId)
		if err != nil {
			return nil, err
		}
		line.UnitPrice = &unitPrice
		line.Amount = &lineAmount
		bill.Lines = append(bill.Lines, &line)
	}

	return &bill, rows.Err()
}

func (r *PostgresBillRepository) UpdateBill(ctx context.Context, bill *pb.Bill) (*pb.Bill, error) {
	if _, err := getBillOrgID(ctx); err != nil {
		return nil, err
	}
	var result *pb.Bill
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = r.UpdateBillWithTx(ctx, tx, bill)
		return err
	})
	return result, err
}

func (r *PostgresBillRepository) UpdateBillWithTx(ctx context.Context, tx *sql.Tx, bill *pb.Bill) (*pb.Bill, error) {
	if bill == nil {
		return nil, errors.New("cannot update nil bill")
	}

	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return nil, err
	}
	bill.OrgId = orgID

	queryHeader := `
		UPDATE bills
		SET vendor_id = $1, status = $2, amount_units = $3, amount_currency = $4, amount_scale = $5, bill_date = $6, due_date = $7, updated_at = NOW()
		WHERE id = $8 AND org_id = $9
	`
	res, err := tx.ExecContext(ctx, queryHeader, bill.VendorId, bill.Status.String(), bill.Amount.Amount, bill.Amount.Currency, bill.Amount.Scale, bill.BillDate.AsTime(), bill.DueDate.AsTime(), bill.Id, orgID)
	if err != nil {
		return nil, err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if rowsAffected == 0 {
		return nil, fmt.Errorf("bill not found or policy restriction: %s", bill.Id)
	}

	// Delete existing lines
	_, err = tx.ExecContext(ctx, "DELETE FROM bill_lines WHERE bill_id = $1 AND org_id = $2", bill.Id, orgID)
	if err != nil {
		return nil, err
	}

	// Insert new lines
	queryLine := `
		INSERT INTO bill_lines (id, org_id, bill_id, description, quantity, unit_price_units, unit_price_currency, unit_price_scale, amount_units, amount_currency, amount_scale, account_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NOW(), NOW())
	`
	for _, line := range bill.Lines {
		if line.Id == "" {
			line.Id = uuid.New().String()
		}
		line.BillId = bill.Id
		_, err = tx.ExecContext(ctx, queryLine, line.Id, orgID, line.BillId, line.Description, line.Quantity, line.UnitPrice.Amount, line.UnitPrice.Currency, line.UnitPrice.Scale, line.Amount.Amount, line.Amount.Currency, line.Amount.Scale, line.AccountId)
		if err != nil {
			return nil, err
		}
	}

	return r.GetBillWithTx(ctx, tx, bill.Id)
}

func (r *PostgresBillRepository) UpdateBillStatus(ctx context.Context, id string, status pb.BillStatus) error {
	if _, err := getBillOrgID(ctx); err != nil {
		return err
	}
	return r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		return r.UpdateBillStatusWithTx(ctx, tx, id, status)
	})
}

func (r *PostgresBillRepository) UpdateBillStatusWithTx(ctx context.Context, tx *sql.Tx, id string, status pb.BillStatus) error {
	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return err
	}
	query := `
		UPDATE bills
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
		return fmt.Errorf("bill not found or policy restriction: %s", id)
	}
	return nil
}

func (r *PostgresBillRepository) ListBills(ctx context.Context, statusFilter pb.BillStatus) ([]*pb.Bill, error) {
	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return nil, err
	}

	var bills []*pb.Bill

	err = r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var rows *sql.Rows
		var err error

		if statusFilter == pb.BillStatus_BILL_STATUS_UNSPECIFIED {
			query := `
				SELECT 
					b.id, b.org_id, b.vendor_id, b.status, b.amount_units, b.amount_currency, b.amount_scale, b.bill_date, b.due_date, b.created_at, b.updated_at,
					l.id, l.bill_id, l.description, l.quantity, l.unit_price_units, l.unit_price_currency, l.unit_price_scale, l.amount_units, l.amount_currency, l.amount_scale, l.account_id
				FROM bills b
				LEFT JOIN bill_lines l ON b.id = l.bill_id AND b.org_id = l.org_id
				WHERE b.org_id = $1
				ORDER BY b.created_at DESC, l.created_at ASC
			`
			rows, err = tx.QueryContext(ctx, query, orgID)
		} else {
			query := `
				SELECT 
					b.id, b.org_id, b.vendor_id, b.status, b.amount_units, b.amount_currency, b.amount_scale, b.bill_date, b.due_date, b.created_at, b.updated_at,
					l.id, l.bill_id, l.description, l.quantity, l.unit_price_units, l.unit_price_currency, l.unit_price_scale, l.amount_units, l.amount_currency, l.amount_scale, l.account_id
				FROM bills b
				LEFT JOIN bill_lines l ON b.id = l.bill_id AND b.org_id = l.org_id
				WHERE b.org_id = $1 AND b.status = $2
				ORDER BY b.created_at DESC, l.created_at ASC
			`
			rows, err = tx.QueryContext(ctx, query, orgID, statusFilter.String())
		}

		if err != nil {
			return err
		}
		defer rows.Close()

		billMap := make(map[string]*pb.Bill)

		for rows.Next() {
			var billID, oID, vendID, statusStr string
			var amountUnits int64
			var amountCurrency string
			var amountScale int32
			var billTime, dueTime, createdTime, updatedTime time.Time

			var lineID, lineBillID, lineDesc sql.NullString
			var lineQty sql.NullFloat64
			var upUnits, lAmountUnits sql.NullInt64
			var upCurrency, lCurrency sql.NullString
			var upScale, lScale sql.NullInt32
			var lineAcctID sql.NullString

			err = rows.Scan(
				&billID, &oID, &vendID, &statusStr, &amountUnits, &amountCurrency, &amountScale, &billTime, &dueTime, &createdTime, &updatedTime,
				&lineID, &lineBillID, &lineDesc, &lineQty, &upUnits, &upCurrency, &upScale, &lAmountUnits, &lCurrency, &lScale, &lineAcctID,
			)
			if err != nil {
				return err
			}

			bill, exists := billMap[billID]
			if !exists {
				bill = &pb.Bill{
					Id:         billID,
					OrgId:      oID,
					VendorId:   vendID,
					Status:     pb.BillStatus(pb.BillStatus_value[statusStr]),
					Amount: &pb.Money{
						Amount:   amountUnits,
						Currency: amountCurrency,
						Scale:    amountScale,
					},
					BillDate:  timestamppb.New(billTime),
					DueDate:   timestamppb.New(dueTime),
					CreatedAt: timestamppb.New(createdTime),
					UpdatedAt: timestamppb.New(updatedTime),
					Lines:     []*pb.BillLine{},
				}
				billMap[billID] = bill
				bills = append(bills, bill)
			}

			if lineID.Valid && lineID.String != "" {
				line := &pb.BillLine{
					Id:        lineID.String,
					BillId:    lineBillID.String,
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
				bill.Lines = append(bill.Lines, line)
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return bills, nil
}

func (r *PostgresBillRepository) RecordPayment(ctx context.Context, billID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Bill, error) {
	if _, err := getBillOrgID(ctx); err != nil {
		return nil, err
	}
	var bill *pb.Bill
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		paymentID := uuid.New().String()
		bill, err = r.RecordPaymentWithTx(ctx, tx, paymentID, billID, paymentAmount, paymentDate, journalEntryID)
		return err
	})
	return bill, err
}

func (r *PostgresBillRepository) RecordPaymentWithTx(ctx context.Context, tx *sql.Tx, paymentID string, billID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Bill, error) {
	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return nil, err
	}
	query := `
		INSERT INTO bill_payments (id, org_id, bill_id, amount_units, amount_currency, amount_scale, payment_date, journal_entry_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
	`
	_, err = tx.ExecContext(ctx, query, paymentID, orgID, billID, paymentAmount.Amount, paymentAmount.Currency, paymentAmount.Scale, paymentDate, journalEntryID)
	if err != nil {
		return nil, err
	}

	return r.GetBillWithTx(ctx, tx, billID)
}

func (r *PostgresBillRepository) GetUnpaidBalance(ctx context.Context, billID string) (*pb.Money, error) {
	if _, err := getBillOrgID(ctx); err != nil {
		return nil, err
	}
	var balance *pb.Money
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		balance, err = r.GetUnpaidBalanceWithTx(ctx, tx, billID)
		return err
	})
	return balance, err
}

func (r *PostgresBillRepository) GetUnpaidBalanceWithTx(ctx context.Context, tx *sql.Tx, billID string) (*pb.Money, error) {
	orgID, err := getBillOrgID(ctx)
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
			   (SELECT SUM(amount_units) FROM bill_payments WHERE bill_id = $1 AND org_id = $2) as paid_units
		FROM bills
		WHERE id = $1 AND org_id = $2
	`
	err = tx.QueryRowContext(ctx, query, billID, orgID).Scan(&amountUnits, &amountCurrency, &amountScale, &paidUnits)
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

func (r *PostgresBillRepository) DeleteBillWithTx(ctx context.Context, tx *sql.Tx, id string) error {
	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM bills WHERE id = $1 AND org_id = $2", id, orgID)
	return err
}

func (r *PostgresBillRepository) DeletePaymentWithTx(ctx context.Context, tx *sql.Tx, paymentID string) error {
	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM bill_payments WHERE id = $1 AND org_id = $2", paymentID, orgID)
	return err
}

func (r *PostgresBillRepository) UpdatePaymentJournalEntryID(ctx context.Context, paymentID string, journalEntryID string) error {
	orgID, err := getBillOrgID(ctx)
	if err != nil {
		return err
	}
	return r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE bill_payments SET journal_entry_id = $1 WHERE id = $2 AND org_id = $3", journalEntryID, paymentID, orgID)
		return err
	})
}
