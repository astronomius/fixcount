package db

import (
	"database/sql"
)

// SetupSchema creates all necessary tables and indexes in DuckDB.
func SetupSchema(db *sql.DB) error {
	queries := []string{
		// 1. Accounts cache table
		`CREATE TABLE IF NOT EXISTS accounts (
			id VARCHAR PRIMARY KEY,
			org_id VARCHAR NOT NULL,
			code VARCHAR NOT NULL,
			name VARCHAR NOT NULL,
			type INTEGER NOT NULL,
			parent_id VARCHAR
		);`,

		// 2. Journal entries header table
		`CREATE TABLE IF NOT EXISTS journal_entries (
			id VARCHAR PRIMARY KEY,
			org_id VARCHAR NOT NULL,
			memo VARCHAR NOT NULL,
			posted_at TIMESTAMP NOT NULL
		);`,

		// 3. Entry lines details table
		`CREATE TABLE IF NOT EXISTS entry_lines (
			id VARCHAR PRIMARY KEY,
			org_id VARCHAR NOT NULL,
			journal_entry_id VARCHAR NOT NULL,
			account_id VARCHAR NOT NULL,
			debit_units BIGINT NOT NULL,
			debit_scale INTEGER NOT NULL,
			credit_units BIGINT NOT NULL,
			credit_scale INTEGER NOT NULL,
			currency VARCHAR(3) NOT NULL
		);`,

		// Indexes
		`CREATE INDEX IF NOT EXISTS idx_accounts_org_id ON accounts (org_id);`,
		`CREATE INDEX IF NOT EXISTS idx_journal_entries_org_posted ON journal_entries (org_id, posted_at DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_entry_lines_journal ON entry_lines (org_id, journal_entry_id);`,
		`CREATE INDEX IF NOT EXISTS idx_entry_lines_account_lookup ON entry_lines (org_id, account_id);`,
	}

	for _, query := range queries {
		if _, err := db.Exec(query); err != nil {
			return err
		}
	}

	return nil
}
