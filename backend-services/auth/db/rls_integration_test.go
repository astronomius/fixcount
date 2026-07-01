package db

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

func runAllMigrations(t *testing.T, db *sql.DB) {
	t.Helper()

	// List of up migrations to run in sequence
	migrations := []string{
		"../../account/db/migrations/000001_create_accounts.up.sql",
		"../../account/db/migrations/000002_enable_rls.up.sql",
		"../../ledger/db/migrations/000001_create_journal_entries.up.sql",
		"../../ledger/db/migrations/000002_create_entry_lines.up.sql",
		"../../ledger/db/migrations/000003_add_pagination_index.up.sql",
		"../../ledger/db/migrations/000004_enable_rls.up.sql",
	}

	// Tearing down first
	tearDownSQLs := []string{
		"DROP POLICY IF EXISTS tenant_entry_lines_policy ON entry_lines;",
		"DROP POLICY IF EXISTS tenant_journal_entries_policy ON journal_entries;",
		"DROP POLICY IF EXISTS tenant_accounts_policy ON accounts;",
		"DROP TABLE IF EXISTS entry_lines;",
		"DROP TABLE IF EXISTS journal_entries;",
		"DROP TABLE IF EXISTS accounts;",
	}

	for _, sqlCmd := range tearDownSQLs {
		_, _ = db.Exec(sqlCmd)
	}

	for _, path := range migrations {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read migration file %s: %v", path, err)
		}
		_, err = db.Exec(string(content))
		if err != nil {
			t.Fatalf("failed to run migration %s: %v", path, err)
		}
	}
}

func TestRLSIsolation(t *testing.T) {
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
		t.Skip("skipping database integration test since database is offline")
	}

	runAllMigrations(t, dbConn)

	// Create a non-superuser role to test Row Level Security (RLS).
	// Superusers (like ledger_svc_user) always bypass RLS.
	_, _ = dbConn.Exec("DROP ROLE IF EXISTS test_rls_user")
	_, err = dbConn.Exec("CREATE ROLE test_rls_user WITH LOGIN PASSWORD 'test_rls_pass'")
	if err != nil {
		t.Fatalf("failed to create test_rls_user: %v", err)
	}
	defer dbConn.Exec("DROP ROLE IF EXISTS test_rls_user")

	_, err = dbConn.Exec("GRANT SELECT, INSERT, UPDATE, DELETE ON accounts TO test_rls_user")
	if err != nil {
		t.Fatalf("failed to grant permissions to test_rls_user: %v", err)
	}

	// Connect to database as the non-superuser role
	testConnStr := "host=localhost port=5432 user=test_rls_user password=test_rls_pass dbname=accounting_ledger sslmode=disable"
	testConn, err := sql.Open("postgres", testConnStr)
	if err != nil {
		t.Fatalf("failed to connect to database as test_rls_user: %v", err)
	}
	defer testConn.Close()

	insertData := func(orgID, id, code, name string) {
		tx, err := testConn.Begin()
		if err != nil {
			t.Fatalf("failed to begin insert transaction: %v", err)
		}
		defer tx.Rollback()

		_, err = tx.Exec("SELECT set_config('app.current_org_id', $1, true)", orgID)
		if err != nil {
			t.Fatalf("failed to set local current_org_id: %v", err)
		}

		_, err = tx.Exec("INSERT INTO accounts (id, org_id, code, name, type, parent_id, created_at, updated_at) VALUES ($1, $2, $3, $4, 1, NULL, NOW(), NOW())", id, orgID, code, name)
		if err != nil {
			t.Fatalf("failed to insert seed account: %v", err)
		}

		if err := tx.Commit(); err != nil {
			t.Fatalf("failed to commit seed transaction: %v", err)
		}
	}

	insertData("tenant-a-uuid", "a0000000-0000-0000-0000-000000000001", "1000", "Cash Tenant A")
	insertData("tenant-b-uuid", "b0000000-0000-0000-0000-000000000001", "1000", "Cash Tenant B")

	// Read Isolation Verification:
	// 1. SET LOCAL app.current_org_id = 'tenant-a-uuid'
	tx, err := testConn.Begin()
	if err != nil {
		t.Fatalf("failed to start read transaction: %v", err)
	}
	_, _ = tx.Exec("SELECT set_config('app.current_org_id', 'tenant-a-uuid', true)")
	rows, err := tx.Query("SELECT id, name FROM accounts")
	if err != nil {
		t.Fatalf("failed to query accounts: %v", err)
	}
	var countA int
	for rows.Next() {
		countA++
		var id, name string
		_ = rows.Scan(&id, &name)
		if id != "a0000000-0000-0000-0000-000000000001" {
			t.Errorf("Tenant A read Tenant B data: %s", id)
		}
	}
	rows.Close()
	tx.Rollback()

	if countA != 1 {
		t.Errorf("expected 1 account for Tenant A, got %d", countA)
	}

	// 2. SET LOCAL app.current_org_id = 'tenant-b-uuid'
	tx, err = testConn.Begin()
	if err != nil {
		t.Fatalf("failed to start read transaction: %v", err)
	}
	_, _ = tx.Exec("SELECT set_config('app.current_org_id', 'tenant-b-uuid', true)")
	rows, err = tx.Query("SELECT id, name FROM accounts")
	if err != nil {
		t.Fatalf("failed to query accounts: %v", err)
	}
	var countB int
	for rows.Next() {
		countB++
		var id, name string
		_ = rows.Scan(&id, &name)
		if id != "b0000000-0000-0000-0000-000000000001" {
			t.Errorf("Tenant B read Tenant A data: %s", id)
		}
	}
	rows.Close()
	tx.Rollback()

	if countB != 1 {
		t.Errorf("expected 1 account for Tenant B, got %d", countB)
	}

	// 3. Bound transaction with empty setting ("")
	tx, err = testConn.Begin()
	if err != nil {
		t.Fatalf("failed to start read transaction: %v", err)
	}
	_, _ = tx.Exec("SELECT set_config('app.current_org_id', '', true)")
	rows, err = tx.Query("SELECT id, name FROM accounts")
	if err != nil {
		t.Fatalf("failed to query accounts: %v", err)
	}
	var countEmpty int
	for rows.Next() {
		countEmpty++
	}
	rows.Close()
	tx.Rollback()

	if countEmpty != 0 {
		t.Errorf("expected 0 accounts for empty tenant context, got %d", countEmpty)
	}

	// Write Isolation Verification:
	// Bound transaction with Tenant A, attempt to insert Tenant B row.
	tx, err = testConn.Begin()
	if err != nil {
		t.Fatalf("failed to start write transaction: %v", err)
	}
	defer tx.Rollback()

	_, _ = tx.Exec("SELECT set_config('app.current_org_id', 'tenant-a-uuid', true)")
	// Inserting a row with org_id 'tenant-b-uuid' while current setting is 'tenant-a-uuid'
	// should fail WITH CHECK option violation
	_, err = tx.Exec("INSERT INTO accounts (id, org_id, code, name, type, parent_id, created_at, updated_at) VALUES ($1, $2, $3, $4, 1, NULL, NOW(), NOW())", "c0000000-0000-0000-0000-000000000001", "tenant-b-uuid", "2000", "Leaked Cash")
	if err == nil {
		t.Error("expected transaction to fail due to RLS WITH CHECK policy violation, but it succeeded")
	}
}
