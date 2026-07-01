package db

import (
	"database/sql"
	"os"

	_ "github.com/marcboeker/go-duckdb"
)

// InitDB initializes the DuckDB connection.
func InitDB() (*sql.DB, error) {
	dbPath := os.Getenv("DUCKDB_PATH")
	// If empty, DuckDB will run in-memory.
	db, err := sql.Open("duckdb", dbPath)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if dbPath == "" {
		db.SetMaxOpenConns(1)
	}
	return db, nil
}
