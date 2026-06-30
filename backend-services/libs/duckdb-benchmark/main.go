package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"math/rand"
	"os"
	"time"

	duckdb "github.com/marcboeker/go-duckdb"
)

// BenchmarkMetrics stores execution times, latency, and throughput values.
type BenchmarkMetrics struct {
	IngestionDuration  time.Duration
	IngestionRate      float64
	TrialBalanceMillis int64
	PandLMillis        int64
	FileSizeBytes      int64
}

// RunBenchmark runs the complete spike: schema creation, synthetic generation, ingestion, and OLAP queries.
func RunBenchmark(dbPath string) (*BenchmarkMetrics, error) {
	connector, err := duckdb.NewConnector(dbPath, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create duckdb connector: %w", err)
	}
	defer connector.Close()

	db := sql.OpenDB(connector)
	defer db.Close()

	// 1. Create table
	_, err = db.Exec(`
		DROP TABLE IF EXISTS entry_lines;
		CREATE TABLE entry_lines (
			id VARCHAR,
			org_id VARCHAR,
			account_id VARCHAR,
			debit_amount BIGINT,
			credit_amount BIGINT,
			currency VARCHAR,
			scale INTEGER,
			created_at TIMESTAMP
		);
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to create table: %w", err)
	}

	// 2. Setup synthetic generators
	orgs := []string{"org-1", "org-2", "org-3", "org-4", "org-5"}
	// 100 IFRS accounts:
	// Assets (1xxx), Liabilities (2xxx), Equity (3xxx), Revenue (4xxx), Expenses (5xxx)
	accounts := make([]string, 100)
	for i := 0; i < 100; i++ {
		prefix := 1 + (i % 5) // distributes across 1 to 5
		accounts[i] = fmt.Sprintf("%d%03d", prefix, i)
	}

	totalEntries := 250000 // 250k balanced entries * 2 lines = 500k lines
	log.Printf("Generating and ingesting %d double-entry lines using Appender API...\n", totalEntries*2)

	rng := rand.New(rand.NewSource(42))

	startIngest := time.Now()

	// Connect using the driver's Connect method to get driver.Conn for Appender API
	conn, err := connector.Connect(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to obtain driver connection: %w", err)
	}
	defer conn.Close()

	appender, err := duckdb.NewAppenderFromConn(conn, "", "entry_lines")
	if err != nil {
		return nil, fmt.Errorf("failed to create duckdb appender: %w", err)
	}
	defer appender.Close()

	for i := 0; i < totalEntries; i++ {
		org := orgs[rng.Intn(len(orgs))]
		accDebit := accounts[rng.Intn(len(accounts))]
		accCredit := accounts[rng.Intn(len(accounts))]
		amount := int64(100 + rng.Intn(10000))
		txID := fmt.Sprintf("tx-%d", i)
		now := time.Now().Add(time.Duration(-i) * time.Minute)

		// Debit line
		err = appender.AppendRow(
			fmt.Sprintf("%s-d", txID),
			org,
			accDebit,
			amount,
			int64(0),
			"USD",
			2,
			now,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to append debit: %w", err)
		}

		// Credit line
		err = appender.AppendRow(
			fmt.Sprintf("%s-c", txID),
			org,
			accCredit,
			int64(0),
			amount,
			"USD",
			2,
			now,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to append credit: %w", err)
		}
	}

	// Flush and close appender to ensure all data is written before querying
	err = appender.Close()
	if err != nil {
		return nil, fmt.Errorf("failed to close appender: %w", err)
	}

	ingestionDuration := time.Since(startIngest)
	ingestionRate := float64(totalEntries*2) / ingestionDuration.Seconds()

	log.Printf("Ingestion completed in %v (Rate: %.2f lines/sec)\n", ingestionDuration, ingestionRate)

	// 3. Trial Balance Aggregation Query (GROUP BY account_id) with org_id filter
	startTB := time.Now()
	rowsTB, err := db.Query(`
		SELECT account_id, SUM(debit_amount) - SUM(credit_amount) AS balance
		FROM entry_lines
		WHERE org_id = ?
		GROUP BY account_id
		ORDER BY account_id
	`, "org-1")
	if err != nil {
		return nil, fmt.Errorf("trial balance query failed: %w", err)
	}
	defer rowsTB.Close()

	// Consume rows
	tbCount := 0
	for rowsTB.Next() {
		var acc string
		var bal int64
		if err := rowsTB.Scan(&acc, &bal); err != nil {
			return nil, fmt.Errorf("failed to scan trial balance row: %w", err)
		}
		tbCount++
	}
	tbDuration := time.Since(startTB)

	// 4. P&L Calculation with org_id filter
	startPL := time.Now()
	var netIncome int64
	err = db.QueryRow(`
		SELECT COALESCE(SUM(credit_amount) - SUM(debit_amount), 0) AS net_income
		FROM entry_lines
		WHERE org_id = ? AND (account_id LIKE '4%' OR account_id LIKE '5%')
	`, "org-1").Scan(&netIncome)
	if err != nil {
		return nil, fmt.Errorf("p&l query failed: %w", err)
	}
	plDuration := time.Since(startPL)

	// 5. File size info if file-backed
	var fileSize int64
	if dbPath != "" {
		if fi, err := os.Stat(dbPath); err == nil {
			fileSize = fi.Size()
		}
	}

	return &BenchmarkMetrics{
		IngestionDuration:  ingestionDuration,
		IngestionRate:      ingestionRate,
		TrialBalanceMillis: tbDuration.Milliseconds(),
		PandLMillis:        plDuration.Milliseconds(),
		FileSizeBytes:      fileSize,
	}, nil
}

func main() {
	log.Println("Starting DuckDB OLAP Benchmark Spike...")
	metrics, err := RunBenchmark("")
	if err != nil {
		log.Fatalf("Benchmark failed: %v", err)
	}

	fmt.Println("\n=== BENCHMARK METRICS REPORT ===")
	fmt.Printf("Ingestion Duration:  %v\n", metrics.IngestionDuration)
	fmt.Printf("Ingestion Rate:      %.2f lines/sec\n", metrics.IngestionRate)
	fmt.Printf("Trial Balance Query: %d ms\n", metrics.TrialBalanceMillis)
	fmt.Printf("P&L Query:           %d ms\n", metrics.PandLMillis)
	fmt.Println("================================")
}
