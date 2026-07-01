package db

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func runMigrations(t *testing.T, db *sql.DB) {
	t.Helper()
	down, err := os.ReadFile("migrations/000001_create_invoice_schema.down.sql")
	if err == nil {
		_, _ = db.Exec(string(down))
	}
	up, err := os.ReadFile("migrations/000001_create_invoice_schema.up.sql")
	if err != nil {
		t.Fatalf("failed to read up migration: %v", err)
	}
	_, err = db.Exec(string(up))
	if err != nil {
		t.Fatalf("failed to run up migration: %v", err)
	}
}

func TestPostgresInvoiceRepository_RLS(t *testing.T) {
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

	runMigrations(t, dbConn)

	// Create a non-superuser role to test Row Level Security (RLS)
	_, _ = dbConn.Exec("DROP ROLE IF EXISTS test_invoice_rls_user")
	_, err = dbConn.Exec("CREATE ROLE test_invoice_rls_user WITH LOGIN PASSWORD 'test_rls_pass'")
	if err != nil {
		t.Fatalf("failed to create test_invoice_rls_user: %v", err)
	}
	defer dbConn.Exec("DROP ROLE IF EXISTS test_invoice_rls_user")

	_, err = dbConn.Exec("GRANT SELECT, INSERT, UPDATE, DELETE ON invoices, invoice_lines, invoice_payments TO test_invoice_rls_user")
	if err != nil {
		t.Fatalf("failed to grant permissions to test_invoice_rls_user: %v", err)
	}

	// Connect to database as the non-superuser role
	testConnStr := "host=localhost port=5432 user=test_invoice_rls_user password=test_rls_pass dbname=accounting_ledger sslmode=disable"
	testConn, err := sql.Open("postgres", testConnStr)
	if err != nil {
		t.Fatalf("failed to connect to database as test_invoice_rls_user: %v", err)
	}
	defer testConn.Close()

	repo := NewPostgresInvoiceRepository(testConn)

	tenantXCtx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "Tenant-X"})
	tenantYCtx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "Tenant-Y"})

	customerUUID := "a10b2b0e-b79e-4e4b-9e4a-b50a03d19c6a"
	invoiceXID := "a10b2b0e-b79e-4e4b-9e4a-b50a03d19c6d"
	invoiceYID := "a10b2b0e-b79e-4e4b-9e4a-b50a03d19c6e"
	lineXID := "a10b2b0e-b79e-4e4b-9e4a-b50a03d19c6f"
	lineYID := "a10b2b0e-b79e-4e4b-9e4a-b50a03d19c70"

	// 1. Seed invoice for Tenant-X
	invX := &pb.Invoice{
		Id:         invoiceXID,
		OrgId:      "Tenant-X",
		CustomerId: customerUUID,
		Status:     pb.InvoiceStatus_INVOICE_STATUS_DRAFT,
		IssueDate:  timestamppb.New(time.Now()),
		DueDate:    timestamppb.New(time.Now().Add(24 * time.Hour)),
		Amount: &pb.Money{
			Amount:   100,
			Currency: "USD",
			Scale:    2,
		},
		Lines: []*pb.InvoiceLine{
			{
				Id:        lineXID,
				Quantity:  1.0,
				UnitPrice: &pb.Money{Amount: 100, Currency: "USD", Scale: 2},
				Amount:    &pb.Money{Amount: 100, Currency: "USD", Scale: 2},
				AccountId: "4000",
			},
		},
	}

	_, err = repo.CreateInvoice(tenantXCtx, invX)
	if err != nil {
		t.Fatalf("failed to create Tenant-X invoice: %v", err)
	}

	// 2. Seed invoice for Tenant-Y
	invY := &pb.Invoice{
		Id:         invoiceYID,
		OrgId:      "Tenant-Y",
		CustomerId: customerUUID,
		Status:     pb.InvoiceStatus_INVOICE_STATUS_DRAFT,
		IssueDate:  timestamppb.New(time.Now()),
		DueDate:    timestamppb.New(time.Now().Add(24 * time.Hour)),
		Amount: &pb.Money{
			Amount:   200,
			Currency: "USD",
			Scale:    2,
		},
		Lines: []*pb.InvoiceLine{
			{
				Id:        lineYID,
				Quantity:  2.0,
				UnitPrice: &pb.Money{Amount: 100, Currency: "USD", Scale: 2},
				Amount:    &pb.Money{Amount: 200, Currency: "USD", Scale: 2},
				AccountId: "4000",
			},
		},
	}

	_, err = repo.CreateInvoice(tenantYCtx, invY)
	if err != nil {
		t.Fatalf("failed to create Tenant-Y invoice: %v", err)
	}

	// 3. Assert Read Boundaries: Fetch invoices under Tenant-X context. Tenant-Y invoice must be invisible.
	listX, err := repo.ListInvoices(tenantXCtx, pb.InvoiceStatus_INVOICE_STATUS_UNSPECIFIED)
	if err != nil {
		t.Fatalf("failed to list invoices under Tenant-X: %v", err)
	}

	foundYUnderX := false
	for _, inv := range listX {
		if inv.Id == invoiceYID {
			foundYUnderX = true
		}
	}
	if foundYUnderX {
		t.Error("security breach: Tenant-Y invoice is visible under Tenant-X context")
	}

	// Directly getting invoice Y under Tenant-X context should fail with not found
	_, err = repo.GetInvoice(tenantXCtx, invoiceYID)
	if err == nil {
		t.Error("expected error getting Tenant-Y invoice under Tenant-X context, but got nil")
	}

	// 4. Assert Write Boundaries: Attempt updating Tenant-Y invoice under Tenant-X context.
	invY.Amount.Amount = 999
	_, err = repo.UpdateInvoice(tenantXCtx, invY)
	if err == nil {
		t.Error("expected update failure when trying to update Tenant-Y invoice under Tenant-X context, but got nil")
	}

	// 5. Cascade Policies Check: Delete Tenant-X invoice and check if its lines are deleted.
	// Since we are connected as test_invoice_rls_user, we can use the repository/connection.
	txManager := authinterceptor.NewTransactionManager(testConn)
	err = txManager.ExecuteInTx(tenantXCtx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(tenantXCtx, "DELETE FROM invoices WHERE id = $1", invoiceXID)
		return err
	})
	if err != nil {
		t.Fatalf("failed to delete invoice: %v", err)
	}

	// We must query counts as owner/superuser to bypass RLS, because otherwise RLS won't let us see anything without set_config context
	var lineCount int
	err = dbConn.QueryRow("SELECT COUNT(*) FROM invoice_lines WHERE invoice_id = $1", invoiceXID).Scan(&lineCount)
	if err != nil {
		t.Fatalf("failed to query invoice_lines: %v", err)
	}
	if lineCount != 0 {
		t.Errorf("expected invoice lines to be cascadingly deleted, but found %d remaining", lineCount)
	}
}
