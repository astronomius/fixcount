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
	down, err := os.ReadFile("migrations/000001_create_expense_schema.down.sql")
	if err == nil {
		_, _ = db.Exec(string(down))
	}
	up, err := os.ReadFile("migrations/000001_create_expense_schema.up.sql")
	if err != nil {
		t.Fatalf("failed to read up migration: %v", err)
	}
	_, err = db.Exec(string(up))
	if err != nil {
		t.Fatalf("failed to run up migration: %v", err)
	}
}

func TestPostgresBillRepository_RLS(t *testing.T) {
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
	_, _ = dbConn.Exec("DROP ROLE IF EXISTS test_expense_rls_user")
	_, err = dbConn.Exec("CREATE ROLE test_expense_rls_user WITH LOGIN PASSWORD 'test_rls_pass'")
	if err != nil {
		t.Fatalf("failed to create test_expense_rls_user: %v", err)
	}
	defer dbConn.Exec("DROP ROLE IF EXISTS test_expense_rls_user")

	_, err = dbConn.Exec("GRANT SELECT, INSERT, UPDATE, DELETE ON bills, bill_lines, bill_payments TO test_expense_rls_user")
	if err != nil {
		t.Fatalf("failed to grant permissions to test_expense_rls_user: %v", err)
	}

	// Connect to database as the non-superuser role
	testConnStr := "host=localhost port=5432 user=test_expense_rls_user password=test_rls_pass dbname=accounting_ledger sslmode=disable"
	testConn, err := sql.Open("postgres", testConnStr)
	if err != nil {
		t.Fatalf("failed to connect to database as test_expense_rls_user: %v", err)
	}
	defer testConn.Close()

	repo := NewPostgresBillRepository(testConn)

	tenantXCtx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "Tenant-X"})
	tenantYCtx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "Tenant-Y"})

	vendorUUID := "b10b2b0e-b79e-4e4b-9e4a-b50a03d19c6b"
	billXID := "b10b2b0e-b79e-4e4b-9e4a-b50a03d19c6d"
	billYID := "b10b2b0e-b79e-4e4b-9e4a-b50a03d19c6e"
	lineXID := "b10b2b0e-b79e-4e4b-9e4a-b50a03d19c6f"
	lineYID := "b10b2b0e-b79e-4e4b-9e4a-b50a03d19c70"

	// 1. Seed bill for Tenant-X
	billX := &pb.Bill{
		Id:        billXID,
		OrgId:     "Tenant-X",
		VendorId:  vendorUUID,
		Status:    pb.BillStatus_BILL_STATUS_DRAFT,
		BillDate:  timestamppb.New(time.Now()),
		DueDate:   timestamppb.New(time.Now().Add(24 * time.Hour)),
		Amount: &pb.Money{
			Amount:   100,
			Currency: "USD",
			Scale:    2,
		},
		Lines: []*pb.BillLine{
			{
				Id:        lineXID,
				Quantity:  1.0,
				UnitPrice: &pb.Money{Amount: 100, Currency: "USD", Scale: 2},
				Amount:    &pb.Money{Amount: 100, Currency: "USD", Scale: 2},
				AccountId: "5200",
			},
		},
	}

	_, err = repo.CreateBill(tenantXCtx, billX)
	if err != nil {
		t.Fatalf("failed to create Tenant-X bill: %v", err)
	}

	// 2. Seed bill for Tenant-Y
	billY := &pb.Bill{
		Id:        billYID,
		OrgId:     "Tenant-Y",
		VendorId:  vendorUUID,
		Status:    pb.BillStatus_BILL_STATUS_DRAFT,
		BillDate:  timestamppb.New(time.Now()),
		DueDate:   timestamppb.New(time.Now().Add(24 * time.Hour)),
		Amount: &pb.Money{
			Amount:   200,
			Currency: "USD",
			Scale:    2,
		},
		Lines: []*pb.BillLine{
			{
				Id:        lineYID,
				Quantity:  2.0,
				UnitPrice: &pb.Money{Amount: 100, Currency: "USD", Scale: 2},
				Amount:    &pb.Money{Amount: 200, Currency: "USD", Scale: 2},
				AccountId: "5200",
			},
		},
	}

	_, err = repo.CreateBill(tenantYCtx, billY)
	if err != nil {
		t.Fatalf("failed to create Tenant-Y bill: %v", err)
	}

	// 3. Assert Read Boundaries: Fetch bills under Tenant-X context. Tenant-Y bill must be invisible.
	listX, err := repo.ListBills(tenantXCtx, pb.BillStatus_BILL_STATUS_UNSPECIFIED)
	if err != nil {
		t.Fatalf("failed to list bills under Tenant-X: %v", err)
	}

	foundYUnderX := false
	for _, b := range listX {
		if b.Id == billYID {
			foundYUnderX = true
		}
	}
	if foundYUnderX {
		t.Error("security breach: Tenant-Y bill is visible under Tenant-X context")
	}

	// Directly getting bill Y under Tenant-X context should fail
	_, err = repo.GetBill(tenantXCtx, billYID)
	if err == nil {
		t.Error("expected error getting Tenant-Y bill under Tenant-X context, but got nil")
	}

	// 4. Assert Write Boundaries: Attempt updating Tenant-Y bill under Tenant-X context.
	billY.Amount.Amount = 999
	_, err = repo.UpdateBill(tenantXCtx, billY)
	if err == nil {
		t.Error("expected update failure when trying to update Tenant-Y bill under Tenant-X context, but got nil")
	}

	// 5. Cascade Policies Check: Delete Tenant-X bill and check if its lines are deleted.
	txManager := authinterceptor.NewTransactionManager(testConn)
	err = txManager.ExecuteInTx(tenantXCtx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(tenantXCtx, "DELETE FROM bills WHERE id = $1", billXID)
		return err
	})
	if err != nil {
		t.Fatalf("failed to delete bill: %v", err)
	}

	var lineCount int
	err = dbConn.QueryRow("SELECT COUNT(*) FROM bill_lines WHERE bill_id = $1", billXID).Scan(&lineCount)
	if err != nil {
		t.Fatalf("failed to query bill_lines: %v", err)
	}
	if lineCount != 0 {
		t.Errorf("expected bill lines to be cascadingly deleted, but found %d remaining", lineCount)
	}
}
