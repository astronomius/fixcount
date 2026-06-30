# Architectural Blueprint: Week 2 — Ledger Service Engine & DuckDB OLAP Benchmark

This blueprint specifies the exact architectural requirements, configurations, contracts, schema layouts, interfaces, and testing strategies for the Week 2 milestone of the **Self-Accounting Microservices** project. All paths and layouts conform to the **Option B** monorepo layout established in Week 1.

---

## 1. Project Directory Layout (Option B Extensions)

This directory map extends the Option B workspace layout to include all files created or modified during the Week 2 implementation phase.

```text
. (Workspace Root)
├── docker-compose.yml                                  # Root Docker-Compose for Postgres local-infra
├── go.mod                                              # Root Go module
├── go.sum
├── go.work                                             # Go workspace incorporating modules
├── proto/                                              # Protocol Buffer definitions and CLI configs
│   ├── buf.yaml
│   ├── buf.gen.yaml
│   └── accounting/
│       └── v1/
│           ├── core.proto                              # Shared schemas (Money, OrgContext, etc.)
│           └── ledger.proto                            # NEW: LedgerService contract definition
├── backend-services/                                   # Go microservices root directory
│   ├── account/
│   │   ├── go.mod
│   │   └── main.go
│   ├── libs/                                           # Shared backend libraries and utilities
│   │   ├── go.mod
│   │   ├── placeholder.go
│   │   └── duckdb-benchmark/                           # NEW: DuckDB OLAP performance spike
│   │       ├── main.go                                 # Synthetics generation & query engine runner
│   │       └── benchmark_test.go                       # Performance verification suite
│   └── ledger/                                         # Core double-entry ledger engine service
│       ├── go.mod
│       ├── main.go                                     # Server entrypoint
│       ├── db/                                         # Storage and persistence layer
│       │   ├── repository.go                           # PostgreSQL ledger repository
│       │   ├── repository_test.go                      # Integration tests for ACID transactions
│       │   └── migrations/                             # DDL schemas (Up/Down)
│       │       ├── 000001_create_journal_entries.up.sql
│       │       ├── 000001_create_journal_entries.down.sql
│       │       ├── 000002_create_entry_lines.up.sql
│       │       └── 000002_create_entry_lines.down.sql
│       ├── domain/                                     # Core financial logic validations
│       │   ├── validator.go                            # Ledger validation rules
│       │   └── validator_test.go                       # Table-driven unit tests
│       └── server/
│           └── handler.go                              # gRPC handler mapping calls to repository
└── docs/
    ├── prds/
    │   ├── week_1_prd.md
    │   └── week_2_prd.md
    ├── plans/
    │   ├── week_1_plan.md
    │   └── week_2_plan.md
    └── blueprints/
        ├── week_1_blueprint.md
        └── week_2_blueprint.md                         # This file
```

---

## 2. Protobuf Schema Contract

Defined in [ledger.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/ledger.proto), this file declares the `LedgerService` contract endpoints and related request/response payloads:

```protobuf
syntax = "proto3";

package accounting.v1;

import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

// Service responsible for double-entry ledger records and streaming updates.
service LedgerService {
  // Records a new journal entry under strict double-entry balancing validations.
  rpc CreateJournalEntry (CreateJournalEntryRequest) returns (CreateJournalEntryResponse);

  // Streams journal entries sequentially to replicate state to read-models (e.g. DuckDB).
  rpc WatchJournalEntries (WatchJournalEntriesRequest) returns (stream WatchJournalEntriesResponse);
}

// Request parameters for creating a balanced journal entry.
message CreateJournalEntryRequest {
  OrgContext context = 1;
  JournalEntry entry = 2;
}

// Response returned upon successful validation and persistence of a journal entry.
message CreateJournalEntryResponse {
  JournalEntry entry = 1;
}

// Request parameters for streaming journal entries.
message WatchJournalEntriesRequest {
  OrgContext context = 1;
  string starting_after_id = 2; // Cursor to resume stream from a given offset (UUID or timestamp representation)
}

// Stream frame wrapping a single journal entry transaction.
message WatchJournalEntriesResponse {
  JournalEntry entry = 1;
}
```

---

## 3. Local PostgreSQL Infrastructure Setup

To configure a reliable, local PostgreSQL container with automated lifecycle health checks, define the root [docker-compose.yml](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/docker-compose.yml):

```yaml
version: '3.8'

services:
  postgres:
    image: postgres:16-alpine
    container_name: self_accounting_postgres
    environment:
      POSTGRES_DB: accounting_ledger
      POSTGRES_USER: ledger_svc_user
      POSTGRES_PASSWORD: ledger_secure_password
    ports:
      - "5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ledger_svc_user -d accounting_ledger"]
      interval: 5s
      timeout: 5s
      retries: 5
      start_period: 5s
    restart: unless-stopped

volumes:
  pgdata:
    driver: local
```

---

## 4. SQL Migration Scripts (DDL Schema)

Migrations are located in the [db/migrations](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/db/migrations) directory. They establish indexes and strict check constraints mirroring double-entry rules.

### 4.1 Migration 1: Journal Entries Table
Handles the core transaction headers.

*   **Up Script** ([000001_create_journal_entries.up.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/db/migrations/000001_create_journal_entries.up.sql)):
    ```sql
    CREATE TABLE IF NOT EXISTS journal_entries (
        id VARCHAR(64) PRIMARY KEY,
        org_id VARCHAR(64) NOT NULL,
        date TIMESTAMPTZ NOT NULL,
        memo TEXT,
        created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
    );

    CREATE INDEX IF NOT EXISTS idx_journal_entries_org_id ON journal_entries(org_id);
    CREATE INDEX IF NOT EXISTS idx_journal_entries_date ON journal_entries(date);
    ```
*   **Down Script** ([000001_create_journal_entries.down.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/db/migrations/000001_create_journal_entries.down.sql)):
    ```sql
    DROP INDEX IF EXISTS idx_journal_entries_date;
    DROP INDEX IF EXISTS idx_journal_entries_org_id;
    DROP TABLE IF EXISTS journal_entries;
    ```

### 4.2 Migration 2: Entry Lines Table
Handles individual debit and credit legs. Includes database-level validations to enforce structural integrity.

*   **Up Script** ([000002_create_entry_lines.up.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/db/migrations/000002_create_entry_lines.up.sql)):
    ```sql
    CREATE TABLE IF NOT EXISTS entry_lines (
        id UUID PRIMARY KEY,
        journal_entry_id VARCHAR(64) NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
        account_id VARCHAR(64) NOT NULL,
        debit_amount BIGINT NOT NULL DEFAULT 0,
        credit_amount BIGINT NOT NULL DEFAULT 0,
        currency VARCHAR(3) NOT NULL,
        scale INTEGER NOT NULL,
        
        -- Enforces that a line cannot represent both debit and credit, nor neither
        CONSTRAINT chk_single_leg CHECK (
            (debit_amount > 0 AND credit_amount = 0) OR
            (credit_amount > 0 AND debit_amount = 0)
        )
    );

    CREATE INDEX IF NOT EXISTS idx_entry_lines_journal_entry_id ON entry_lines(journal_entry_id);
    CREATE INDEX IF NOT EXISTS idx_entry_lines_account_id ON entry_lines(account_id);
    ```
*   **Down Script** ([000002_create_entry_lines.down.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/db/migrations/000002_create_entry_lines.down.sql)):
    ```sql
    DROP INDEX IF EXISTS idx_entry_lines_account_id;
    DROP INDEX IF EXISTS idx_entry_lines_journal_entry_id;
    DROP TABLE IF EXISTS entry_lines;
    ```

---

## 5. Go Structural Specifications

### 5.1 Validation Engine Interface and Structures
Located in [validator.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/domain/validator.go), this package defines the interface and errors for ledger validation:

```go
package domain

import (
	"context"
	"errors"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

var (
	ErrMinLinesRequired      = errors.New("ledger constraint violated: a journal entry must contain at least 2 entry lines")
	ErrUnbalancedLedger      = errors.New("ledger constraint violated: sum of debits does not equal sum of credits")
	ErrNonPositiveAmount     = errors.New("ledger constraint violated: monetary amounts must be strictly positive (> 0)")
	ErrOrgContextMismatch    = errors.New("tenant protection violated: organization context ID does not match entity org ID")
	ErrInvalidLegStructure   = errors.New("ledger constraint violated: an entry line must have exactly one debit or credit leg set")
	ErrCurrencyMismatch      = errors.New("currency violation: all entry lines must share the identical currency ISO code")
	ErrScaleMismatch         = errors.New("precision violation: all entry lines must share the identical scaling factor")
)

// LedgerValidator defines core validations to safeguard the integrity of double-entry logs.
type LedgerValidator interface {
	// ValidateJournalEntry runs structural, tenant, and mathematical checks on the incoming payload.
	ValidateJournalEntry(ctx context.Context, orgCtx *pb.OrgContext, entry *pb.JournalEntry) error
}

// DefaultLedgerValidator implements the LedgerValidator contract.
type DefaultLedgerValidator struct{}

// NewLedgerValidator generates a pointer to an active DefaultLedgerValidator.
func NewLedgerValidator() LedgerValidator {
	return &DefaultLedgerValidator{}
}
```

### 5.2 Repository Layer Interface
Located in [repository.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/db/repository.go), this handles transactional storage:

```go
package db

import (
	"context"
	"database/sql"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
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
	db *sql.DB
}

// NewPostgresLedgerRepository wraps the database connection pool in a repository struct.
func NewPostgresLedgerRepository(db *sql.DB) LedgerRepository {
	return &PostgresLedgerRepository{db: db}
}
```

---

## 6. DuckDB OLAP Benchmark Spike

The DuckDB performance spike resides in the shared directory [libs/duckdb-benchmark](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/duckdb-benchmark) within the `libs` Go module.

### 6.1 Package File Layout
```text
backend-services/libs/duckdb-benchmark/
├── main.go                   # Binary entrypoint executing synthetics, ingestion, and OLAP query metrics
└── benchmark_test.go         # Test asserts enforcing latency threshold (< 100ms for 500k aggregates)
```

### 6.2 Driver Imports and Scaffolding
The spike uses the `go-duckdb` CGO driver. The binary implements the following file structure and import hooks in [main.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/duckdb-benchmark/main.go):

```go
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"math/rand"
	"sync"
	"time"

	// CGO Driver import mapping the database/sql "duckdb" interface
	_ "github.com/marcboeker/go-duckdb"
)

// BenchmarkMetrics stores execution times, latency, and throughput values.
type BenchmarkMetrics struct {
	IngestionDuration  time.Duration
	IngestionRate      float64
	TrialBalanceMillis int64
	PandLMillis        int64
	MemoryUsageBytes   uint64
	FileSizeBytes      int64
}

// SyntheticGenerator generates high-velocity entries distributed across accounts and tenants.
type SyntheticGenerator struct {
	AccountCodes []string
	OrgIDs       []string
}

func main() {
	log.Println("Starting DuckDB OLAP Benchmark Spike...")
	// 1. Establish In-Memory connection: db, err := sql.Open("duckdb", "")
	// 2. Establish File-Backed connection: db, err := sql.Open("duckdb", "metrics.duckdb")
	// 3. Generate 500,000 balanced entry lines distributed across 5 orgs and 100 IFRS accounts
	// 4. Ingest concurrently inside transaction blocks
	// 5. Run Trial Balance aggregation query (GROUP BY account_id)
	// 6. Run P&L calculation (Asset/Liability filters)
	// 7. Verify latencies < 100ms and print Metrics Report
}
```

---

## 7. Verification & Testing Seams

Verification strategies map to three critical seams:

| Seam Type | Target Component | File Location | Validation Rule | Command |
| :--- | :--- | :--- | :--- | :--- |
| **Logic Seam** | Core Validator | [validator_test.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/domain/validator_test.go) | Asserts error on: unbalanced entries, negative values, single leg violations, mismatched tenant contexts. | `go test ./backend-services/ledger/domain/...` |
| **Database Seam** | ACID Rollback | [repository_test.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/db/repository_test.go) | Asserts that any error saving `entry_lines` triggers a full rollback, leaving `journal_entries` unaffected. | `go test ./backend-services/ledger/db/...` |
| **Performance Seam**| OLAP Benchmark | [benchmark_test.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/duckdb-benchmark/benchmark_test.go) | Asserts that Trial Balance and P&L query execution over 500,000 records takes `< 100ms`. | `go test ./backend-services/libs/duckdb-benchmark/...` |
