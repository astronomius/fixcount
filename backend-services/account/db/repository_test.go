package db

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func runMigrations(t *testing.T, db *sql.DB) {
	t.Helper()

	// 1. Run Down migrations first to ensure clean state
	down1, err := os.ReadFile("migrations/000001_create_accounts.down.sql")
	if err != nil {
		t.Fatalf("failed to read down migration 1: %v", err)
	}
	_, err = db.Exec(string(down1))
	if err != nil {
		t.Logf("Warning: down migration 1 failed: %v", err)
	}

	// 2. Run Up migration 1
	up1, err := os.ReadFile("migrations/000001_create_accounts.up.sql")
	if err != nil {
		t.Fatalf("failed to read up migration 1: %v", err)
	}
	_, err = db.Exec(string(up1))
	if err != nil {
		t.Fatalf("failed to run up migration 1: %v", err)
	}
}

func TestPostgresAccountRepository_CRUDAndConstraints(t *testing.T) {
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

	repo := NewPostgresAccountRepository(dbConn)
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "org-crud"})

	// 1. Create and Get
	acc1 := &pb.Account{
		Id:    "a0000000-0000-0000-0000-000000000001",
		OrgId: "org-crud",
		Code:  "1000",
		Name:  "Asset Account",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}

	created, err := repo.CreateAccount(ctx, acc1)
	if err != nil {
		t.Fatalf("failed to create account: %v", err)
	}
	if created.Name != acc1.Name {
		t.Errorf("expected name %s, got %s", acc1.Name, created.Name)
	}

	retrieved, err := repo.GetAccount(ctx, "org-crud", "a0000000-0000-0000-0000-000000000001")
	if err != nil {
		t.Fatalf("failed to get account: %v", err)
	}
	if retrieved.Code != "1000" {
		t.Errorf("expected code 1000, got %s", retrieved.Code)
	}

	// 2. Unique code within tenant
	dupAcc := &pb.Account{
		Id:    "a0000000-0000-0000-0000-000000000002",
		OrgId: "org-crud",
		Code:  "1000", // Duplicate code for the same org
		Name:  "Another Asset",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, err = repo.CreateAccount(ctx, dupAcc)
	if err == nil {
		t.Fatal("expected error due to unique constraint on (org_id, code), but got nil")
	}

	// But unique code for DIFFERENT tenant should succeed
	diffTenantAcc := &pb.Account{
		Id:    "a0000000-0000-0000-0000-000000000003",
		OrgId: "org-crud-different",
		Code:  "1000", // Same code, different org
		Name:  "Different Org Asset",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, err = repo.CreateAccount(ctx, diffTenantAcc)
	if err != nil {
		t.Fatalf("expected different tenant same code to succeed, but failed: %v", err)
	}
}

func TestPostgresAccountRepository_RestrictDeleteAndHierarchy(t *testing.T) {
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

	repo := NewPostgresAccountRepository(dbConn)
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "org-hierarchy"})

	// 1. Create parent
	parent := &pb.Account{
		Id:    "b0000000-0000-0000-0000-000000000001",
		OrgId: "org-hierarchy",
		Code:  "1000",
		Name:  "Parent Account",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, err = repo.CreateAccount(ctx, parent)
	if err != nil {
		t.Fatalf("failed to create parent: %v", err)
	}

	// 2. Create child referencing parent
	child := &pb.Account{
		Id:       "b0000000-0000-0000-0000-000000000002",
		OrgId:    "org-hierarchy",
		Code:     "1001",
		Name:     "Child Account",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		ParentId: "b0000000-0000-0000-0000-000000000001",
	}
	_, err = repo.CreateAccount(ctx, child)
	if err != nil {
		t.Fatalf("failed to create child: %v", err)
	}

	// 3. Attempt to delete parent (should fail because of ON DELETE RESTRICT)
	err = repo.DeleteAccount(ctx, "org-hierarchy", "b0000000-0000-0000-0000-000000000001")
	if err == nil {
		t.Fatal("expected error deleting parent account with active sub-accounts, but got nil")
	}

	// 4. Delete child first, then parent (should succeed)
	err = repo.DeleteAccount(ctx, "org-hierarchy", "b0000000-0000-0000-0000-000000000002")
	if err != nil {
		t.Fatalf("failed to delete child account: %v", err)
	}

	err = repo.DeleteAccount(ctx, "org-hierarchy", "b0000000-0000-0000-0000-000000000001")
	if err != nil {
		t.Fatalf("failed to delete parent account after child deletion: %v", err)
	}
}

func TestPostgresAccountRepository_CycleDetectionCTE(t *testing.T) {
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

	repo := NewPostgresAccountRepository(dbConn)
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "org-cycle"})

	// Setup hierarchy: A -> B -> C
	a := &pb.Account{
		Id:    "c0000000-0000-0000-0000-000000000001",
		OrgId: "org-cycle",
		Code:  "1000",
		Name:  "A",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	b := &pb.Account{
		Id:       "c0000000-0000-0000-0000-000000000002",
		OrgId:    "org-cycle",
		Code:     "1100",
		Name:     "B",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		ParentId: "c0000000-0000-0000-0000-000000000001",
	}
	c := &pb.Account{
		Id:       "c0000000-0000-0000-0000-000000000003",
		OrgId:    "org-cycle",
		Code:     "1200",
		Name:     "C",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		ParentId: "c0000000-0000-0000-0000-000000000002",
	}

	_, _ = repo.CreateAccount(ctx, a)
	_, _ = repo.CreateAccount(ctx, b)
	_, _ = repo.CreateAccount(ctx, c)

	// Check if making C the parent of A creates a cycle:
	// A becomes child of C, but A is ancestor of C (A -> B -> C).
	// Proposed parent: C ("acc-c"), Child: A ("acc-a")
	isCircular, err := repo.CheckCycle(ctx, "c0000000-0000-0000-0000-000000000003", "c0000000-0000-0000-0000-000000000001")
	if err != nil {
		t.Fatalf("failed to check cycle: %v", err)
	}
	if !isCircular {
		t.Error("expected CheckCycle(C, A) to detect circular relationship, but it did not")
	}

	// Check if making B the parent of A creates a cycle:
	isCircular, err = repo.CheckCycle(ctx, "c0000000-0000-0000-0000-000000000002", "c0000000-0000-0000-0000-000000000001")
	if err != nil {
		t.Fatalf("failed to check cycle: %v", err)
	}
	if !isCircular {
		t.Error("expected CheckCycle(B, A) to detect circular relationship, but it did not")
	}

	// Check if making A the parent of C creates a cycle (it shouldn't, C's current parent is B which has A as parent)
	isCircular, err = repo.CheckCycle(ctx, "c0000000-0000-0000-0000-000000000001", "c0000000-0000-0000-0000-000000000003")
	if err != nil {
		t.Fatalf("failed to check cycle: %v", err)
	}
	if isCircular {
		t.Error("expected CheckCycle(A, C) to be false, but it detected a cycle")
	}
}

func TestPostgresAccountRepository_AtomicSeeding(t *testing.T) {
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

	repo := NewPostgresAccountRepository(dbConn)
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "org-seed"})

	// Seed correct accounts
	accounts := []*pb.Account{
		{Id: "d0000000-0000-0000-0000-000000000001", OrgId: "org-seed", Code: "1000", Name: "Cash", Type: pb.AccountType_ACCOUNT_TYPE_ASSET},
		{Id: "d0000000-0000-0000-0000-000000000002", OrgId: "org-seed", Code: "2000", Name: "Payable", Type: pb.AccountType_ACCOUNT_TYPE_LIABILITY},
	}

	err = repo.SeedAccounts(ctx, "org-seed", accounts)
	if err != nil {
		t.Fatalf("failed to seed accounts: %v", err)
	}

	has, err := repo.HasAccounts(ctx, "org-seed")
	if err != nil || !has {
		t.Fatalf("expected HasAccounts to be true, got %v, error: %v", has, err)
	}

	// Attempt seeding with a duplicate code in the list to test atomicity
	badSeed := []*pb.Account{
		{Id: "d0000000-0000-0000-0000-000000000003", OrgId: "org-seed", Code: "3000", Name: "Equity", Type: pb.AccountType_ACCOUNT_TYPE_EQUITY},
		{Id: "d0000000-0000-0000-0000-000000000003", OrgId: "org-seed", Code: "4000", Name: "Duplicate ID", Type: pb.AccountType_ACCOUNT_TYPE_EQUITY}, // Dup ID!
	}

	err = repo.SeedAccounts(ctx, "org-seed", badSeed)
	if err == nil {
		t.Fatal("expected seeding with duplicate code to fail, but succeeded")
	}

	// Verify that "s-3" (the first item in the bad seed list) was NOT saved, proving atomic rollback
	_, err = repo.GetAccount(ctx, "org-seed", "d0000000-0000-0000-0000-000000000003")
	if err != sql.ErrNoRows {
		t.Fatalf("expected s-3 to not exist (rolled back), but got error: %v", err)
	}
}

func TestPostgresAccountRepository_RowsAffectedChecks(t *testing.T) {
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

	repo := NewPostgresAccountRepository(dbConn)
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "org-crud"})

	// Update non-existent account
	nonExistent := &pb.Account{
		Id:    "e0000000-0000-0000-0000-000000000001",
		OrgId: "org-crud",
		Code:  "9999",
		Name:  "Non Existent",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, err = repo.UpdateAccount(ctx, nonExistent)
	if err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows on update of non-existent account, got %v", err)
	}

	// Delete non-existent account
	err = repo.DeleteAccount(ctx, "org-crud", "e0000000-0000-0000-0000-000000000001")
	if err != sql.ErrNoRows {
		t.Fatalf("expected sql.ErrNoRows on delete of non-existent account, got %v", err)
	}
}

func TestPostgresAccountRepository_CreateAccount_AutoGenerateUUID(t *testing.T) {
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

	repo := NewPostgresAccountRepository(dbConn)
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), &pb.OrgContext{OrgId: "org-uuid-test"})

	acc := &pb.Account{
		OrgId: "org-uuid-test",
		Code:  "1050",
		Name:  "UUID Auto Generate Test Account",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}

	created, err := repo.CreateAccount(ctx, acc)
	if err != nil {
		t.Fatalf("failed to create account: %v", err)
	}

	if created.Id == "" {
		t.Error("expected account ID to be auto-generated, got empty string")
	}

	// Double-check retrieving it works
	retrieved, err := repo.GetAccount(ctx, "org-uuid-test", created.Id)
	if err != nil {
		t.Fatalf("failed to retrieve created account: %v", err)
	}
	if retrieved.Name != acc.Name {
		t.Errorf("expected name %s, got %s", acc.Name, retrieved.Name)
	}
}
