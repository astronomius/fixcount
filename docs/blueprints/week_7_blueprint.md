# Architectural Blueprint: Week 7 — Reporting Service (Materialized DuckDB Read-Model Stream)

This blueprint defines the technical specification for the Week 7 milestone of the **Self-Accounting Microservices** project. It specifies the monorepo workspace directory tree, Protobuf service schemas, DuckDB SQL schemas, and Go code structures/interfaces for the streaming broker, background synchronization worker, tree rollup calculations, and analytical report handlers under the **Option B** directory layout.

---

## 1. Project Directory Layout (Option B Extensions)

This directory map extends the Option B workspace layout to include all files created or modified during the Week 7 implementation phase.

```text
. (Workspace Root)
├── go.work                                             # Go workspace (UPDATED: includes ./backend-services/reporting)
├── proto/                                              # Protocol Buffer definitions and CLI configs
│   ├── buf.yaml
│   ├── buf.gen.yaml
│   └── accounting/
│       └── v1/
│           ├── core.proto                              # Shared schemas (OrgContext, Money, AccountType, etc.)
│           ├── ledger.proto                            # LedgerService contract definition (UPDATED)
│           ├── account.proto                           # AccountService contract definition
│           ├── auth.proto                              # AuthService contract definition
│           ├── invoice.proto                           # InvoiceService contract definition
│           ├── expense.proto                           # ExpenseService contract definition
│           └── reporting.proto                         # NEW: ReportingService contract definition
├── backend-services/                                   # Go microservices root directory
│   ├── libs/                                           # Shared backend libraries and utilities
│   │   └── authinterceptor/                            # Shared auth interceptor package
│   ├── ledger/                                         # Ledger microservice
│   │   ├── go.mod
│   │   ├── main.go
│   │   ├── db/
│   │   │   └── repository.go                           # Handles transactional writing of double-entry rows
│   │   ├── domain/
│   │   │   └── validator.go
│   │   └── server/                                     # NEW: gRPC handlers & Streaming Broker
│   │       ├── server.go                               # Ledger gRPC server implementation
│   │       └── broker.go                               # NEW: Real-time PubSub Broker for WatchJournalEntries
│   └── reporting/                                      # NEW: Reporting microservice
│       ├── go.mod                                      # Module descriptor
│       ├── main.go                                     # Server entrypoint & bootstrap (DuckDB setup, worker start)
│       ├── db/                                         # Data persistence layer
│       │   ├── connection.go                           # NEW: DuckDB database initialization (driver registration)
│       │   └── schema.go                               # NEW: SQL schemas and table generation
│       ├── domain/                                     # Tree Rollup Engine
│       │   ├── model.go                                # NEW: Structs for in-memory accounts and nodes
│       │   └── rollup.go                               # NEW: Post-order traversal logic & calculations
│       ├── worker/                                     # State synchronization daemon
│       │   └── sync_worker.go                          # NEW: gRPC stream subscription, checkpointing, & Appender flush
│       └── server/                                     # gRPC handlers
│           └── handler.go                              # NEW: Handles GetTrialBalance, GetBalanceSheet, GetIncomeStatement
└── docs/
    └── blueprints/
        └── week_7_blueprint.md                         # This file
```

---

## 2. Protobuf Schema Contracts

### 2.1 Reporting Service Contract (`proto/accounting/v1/reporting.proto`)

```protobuf
syntax = "proto3";

package accounting.v1;

import "google/protobuf/timestamp.proto";
import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

// Period definition for date-bounded report queries.
message ReportPeriod {
  google.protobuf.Timestamp start_date = 1;
  google.protobuf.Timestamp end_date = 2;
}

// Flat item line inside a Trial Balance report.
message TrialBalanceItem {
  string account_code = 1;
  string account_name = 2;
  AccountType account_type = 3;
  Money debit_amount = 4;
  Money credit_amount = 5;
}

// Complete Trial Balance representation.
message TrialBalanceReport {
  repeated TrialBalanceItem items = 1;
  Money total_debit = 2;
  Money total_credit = 3;
}

// Node element within hierarchical reports.
message FinancialNode {
  string account_code = 1;
  string account_name = 2;
  Money balance = 3;
  repeated FinancialNode children = 4;
}

// Complete Balance Sheet report with category roots and Net Assets check.
message BalanceSheetReport {
  FinancialNode assets = 1;
  FinancialNode liabilities = 2;
  FinancialNode equity = 3;
  Money net_assets = 4; // Assets - Liabilities
}

// Complete Income Statement report mapping Revenues and Expenses.
message IncomeStatementReport {
  FinancialNode revenue = 1;
  FinancialNode expense = 2;
  Money net_income = 3; // Revenue - Expense
}

// Service defining analytical financial statements generation.
service ReportingService {
  // Retrieves the Trial Balance for a tenant within an optional date range.
  rpc GetTrialBalance (GetTrialBalanceRequest) returns (GetTrialBalanceResponse);

  // Retrieves the Balance Sheet snapshot as of a specific point in time.
  rpc GetBalanceSheet (GetBalanceSheetRequest) returns (GetBalanceSheetResponse);

  // Retrieves the Income Statement representing Net Income over a duration.
  rpc GetIncomeStatement (GetIncomeStatementRequest) returns (GetIncomeStatementResponse);
}

message GetTrialBalanceRequest {
  OrgContext context = 1;
  ReportPeriod period = 2; // Optional date range
}

message GetTrialBalanceResponse {
  TrialBalanceReport report = 1;
}

message GetBalanceSheetRequest {
  OrgContext context = 1;
  google.protobuf.Timestamp balance_date = 2; // Snapshot date
}

message GetBalanceSheetResponse {
  BalanceSheetReport report = 1;
}

message GetIncomeStatementRequest {
  OrgContext context = 1;
  ReportPeriod period = 2;
}

message GetIncomeStatementResponse {
  IncomeStatementReport report = 1;
}
```

### 2.2 Updated Ledger Service Contract (`proto/accounting/v1/ledger.proto`)

```protobuf
syntax = "proto3";

package accounting.v1;

import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

// Service responsible for double-entry ledger records and streaming updates.
service LedgerService {
  // Records a new journal entry under strict double-entry balancing validations.
  rpc CreateJournalEntry(CreateJournalEntryRequest) returns (CreateJournalEntryResponse);

  // Streams journal entries sequentially to replicate state to read-models (e.g. DuckDB).
  rpc WatchJournalEntries(WatchJournalEntriesRequest) returns (stream WatchJournalEntriesResponse);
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

## 3. Database Schema (DuckDB SQL Tables)

The `reporting-service` initializes a local, high-performance in-process **DuckDB** storage system. On service boot, the schema bootstrap logic creates the tables, constraints, and indexes. 

### 3.1 DDL Schema Specifications

```sql
-- 1. Cache table representing Chart of Accounts (COA) metadata.
-- Synchronized dynamically prior to report calculations to prevent stale labels/hierarchies.
CREATE TABLE IF NOT EXISTS accounts (
    id VARCHAR PRIMARY KEY,
    org_id VARCHAR NOT NULL,
    code VARCHAR NOT NULL,
    name VARCHAR NOT NULL,
    type INTEGER NOT NULL, -- Numeric representation matching pb.AccountType
    parent_id VARCHAR
);

-- 2. Materialized read-model header for Journal Entries.
CREATE TABLE IF NOT EXISTS journal_entries (
    id VARCHAR PRIMARY KEY,
    org_id VARCHAR NOT NULL,
    memo VARCHAR NOT NULL,
    posted_at TIMESTAMP NOT NULL
);

-- 3. Materialized read-model lines representing transactional entry legs.
CREATE TABLE IF NOT EXISTS entry_lines (
    id VARCHAR PRIMARY KEY, -- Synthetically generated as: {journal_entry_id}_{line_index}
    org_id VARCHAR NOT NULL,
    journal_entry_id VARCHAR NOT NULL,
    account_id VARCHAR NOT NULL,
    debit_units BIGINT NOT NULL,
    debit_scale INTEGER NOT NULL,
    credit_units BIGINT NOT NULL,
    credit_scale INTEGER NOT NULL,
    currency VARCHAR(3) NOT NULL
);
```

### 3.2 Performance and Isolation Indexes

To support rapid filtration and aggregation by tenant context (`org_id`) and timestamp bounds:

```sql
-- Index COA by organization to speed up lookup joins
CREATE INDEX IF NOT EXISTS idx_accounts_org_id ON accounts (org_id);

-- Composite index to optimize starting_after checkpoint scans and date range partitioning
CREATE INDEX IF NOT EXISTS idx_journal_entries_org_posted ON journal_entries (org_id, posted_at DESC, id DESC);

-- Index lines by entry mapping for rapid retrieval
CREATE INDEX IF NOT EXISTS idx_entry_lines_journal ON entry_lines (org_id, journal_entry_id);

-- Index lines by account and org for aggregations (Trial Balance, P&L, Balance Sheet)
CREATE INDEX IF NOT EXISTS idx_entry_lines_account_lookup ON entry_lines (org_id, account_id);
```

> [!NOTE]
> All entry lines represent monetary values as `BIGINT` units and `INTEGER` scale. The application validates that currency and scale match prior to adding or subtracting values. Multi-currency aggregation is out-of-scope; transactions must match the reporting currency configuration of the tenant.

---

## 4. Go Structural Specifications

### 4.1 Ledger Streaming Broker Interface & Types

The `ledger-service` implements a thread-safe streaming broker that manages client subscriptions and broadcasts newly committed transactions.

#### Directory: `backend-services/ledger/server/broker.go`

```go
package server

import (
	"context"
	"sync"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// Subscription represents an active streaming channel bound to a client stream.
type Subscription struct {
	ID    string               // Unique registration ID
	OrgID string               // Bound organization ID (empty represents global replication listener)
	Ch    chan *pb.JournalEntry // Buffered channel emitting new entries
}

// StreamBroker manages active client channels and coordinates the replication broadcasts.
type StreamBroker interface {
	// Subscribe registers a new subscriber channel. The returned function cancels the subscription.
	Subscribe(ctx context.Context, orgID string) (*Subscription, func())

	// Publish broadcasts the journal entry to all registered matching subscriptions.
	Publish(entry *pb.JournalEntry)
}

// MemoryStreamBroker implements a thread-safe, in-memory StreamBroker.
type MemoryStreamBroker struct {
	mu          sync.RWMutex
	subscribers map[string]*Subscription
	nextID      uint64
}

// NewMemoryStreamBroker creates a new instance of MemoryStreamBroker.
func NewMemoryStreamBroker() *MemoryStreamBroker {
	return &MemoryStreamBroker{
		subscribers: make(map[string]*Subscription),
	}
}
```

#### Streaming Server Implementation Blueprint Details

The gRPC handler for `WatchJournalEntries` leverages both the persistence repository (for catch-up) and the `StreamBroker` (for real-time streaming):

```go
type LedgerServer struct {
	pb.UnimplementedLedgerServiceServer
	dbRepo StreamingLedgerRepository
	broker StreamBroker
}

// StreamingLedgerRepository defines repository operations required to catch up the stream.
type StreamingLedgerRepository interface {
	// StreamJournalEntries retrieves historical journal entries starting after a specific ID or timestamp,
	// ordered sequentially, restricted to the client's org_id.
	StreamJournalEntries(ctx context.Context, orgID string, startingAfterID string, limit int) ([]*pb.JournalEntry, error)
}
```

---

### 4.2 Background Sync Worker (Checkpoint & Appender API)

The background worker in the `reporting-service` subscribes to the ledger stream, manages connection lifecycles, and buffers transactions to perform high-speed batch appends into DuckDB.

#### Directory: `backend-services/reporting/worker/sync_worker.go`

```go
package worker

import (
	"context"
	"database/sql"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// SyncWorkerConfig holds configuration parameters for the sync worker.
type SyncWorkerConfig struct {
	LedgerServiceAddr string        // gRPC endpoint for ledger-service
	BatchSize         int           // Maximum records buffered before writing
	FlushInterval     time.Duration // Maximum duration to hold uncommitted buffer
	RetryInitialDelay time.Duration // Reconnection exponential backoff start
	RetryMaxDelay     time.Duration // Reconnection backoff limit
}

// SyncWorker implements the background daemon that replicates ledger events.
type SyncWorker struct {
	db           *sql.DB
	ledgerClient pb.LedgerServiceClient
	config       SyncWorkerConfig
}

// Checkpoint represents the current synchronization progress read from DuckDB.
type Checkpoint struct {
	LastID       string    // ID of the last processed journal entry
	LastPostedAt time.Time // posted_at timestamp of the last processed entry
}
```

#### Native Appender Connection Workflow

DuckDB's native Appender API bypassed typical parsing overhead, offering fast insert performance. Since `duckdb.NewAppenderFromConn` requires the driver connection type (`*duckdb.Conn`), the implementation uses raw database driver access hooks:

```go
// AppendBatch writes a buffered batch of journal entries and lines within a single database transaction.
func (w *SyncWorker) AppendBatch(ctx context.Context, entries []*pb.JournalEntry) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Get a driver connection from the transaction context
	rawConn, err := tx.Conn(ctx)
	if err != nil {
		return err
	}
	defer rawConn.Close()

	err = rawConn.Raw(func(driverConn interface{}) error {
		// driverConn is expected to be a *duckdb.Conn
		// Instantiate appenders:
		// entryAppender, err := duckdb.NewAppenderFromConn(driverConn, "", "journal_entries")
		// lineAppender, err := duckdb.NewAppenderFromConn(driverConn, "", "entry_lines")
		
		// For each entry, call:
		// entryAppender.AppendRow(...)
		// For each line, call:
		// lineAppender.AppendRow(...)
		
		// Finally:
		// entryAppender.Flush() and Close()
		// lineAppender.Flush() and Close()
		return nil
	})
	if err != nil {
		return err
	}

	return tx.Commit()
}
```

---

### 4.3 Recursive Post-Order Tree Rollup Logic

To produce hierarchical statements (Balance Sheet, Income Statement) from flat aggregated accounts, the service processes accounts as a tree. The rollup calculates sub-account values and aggregates them up to parent nodes using a post-order traversal algorithm.

#### Directory: `backend-services/reporting/domain/rollup.go`

```go
package domain

import (
	"context"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// AccountBalance represents a flat balance aggregate extracted from the DuckDB store.
type AccountBalance struct {
	AccountID    string
	Code         string
	Name         string
	Type         pb.AccountType
	ParentID     string
	DirectDebit  int64
	DirectCredit int64
}

// TreeNode represents a node in the Chart of Accounts tree during rollup calculation.
type TreeNode struct {
	ID              string
	Code            string
	Name            string
	Type            pb.AccountType
	DirectDebit     int64
	DirectCredit    int64
	ParentID        string
	Children        []*TreeNode
	RolledUpBalance int64 // Sum of natural balance (direct + children)
}

// TreeRollupEngine defines operations to perform recursive rollup aggregations.
type TreeRollupEngine interface {
	// BuildTrialBalance compiles the flat balances list into debit/credit items.
	BuildTrialBalance(balances []AccountBalance) (*pb.TrialBalanceReport, error)

	// BuildBalanceSheet constructs the Assets, Liabilities, and Equity hierarchies,
	// dynamically injecting the calculated Net Income as Retained Earnings.
	BuildBalanceSheet(balances []AccountBalance, asOfDate time.Time) (*pb.BalanceSheetReport, error)

	// BuildIncomeStatement compiles Revenues and Expenses hierarchies.
	BuildIncomeStatement(balances []AccountBalance) (*pb.IncomeStatementReport, error)
}
```

#### Mathematical Tree Rollup Rules

Natural balance signs are determined by the account type category:
- **Debit Normal** (Assets & Expenses): `balance = debits - credits`
- **Credit Normal** (Liabilities, Equity, & Revenues): `balance = credits - debits`

The recursive function performs a post-order traversal:

```go
// CalculateDirectBalance returns the balance of the node ignoring its child nodes.
func (n *TreeNode) CalculateDirectBalance() int64 {
	switch n.Type {
	case pb.AccountType_ACCOUNT_TYPE_ASSET, pb.AccountType_ACCOUNT_TYPE_EXPENSE:
		return n.DirectDebit - n.DirectCredit
	case pb.AccountType_ACCOUNT_TYPE_LIABILITY, pb.AccountType_ACCOUNT_TYPE_EQUITY, pb.AccountType_ACCOUNT_TYPE_REVENUE:
		return n.DirectCredit - n.DirectDebit
	default:
		return 0
	}
}

// Rollup computes natural balances recursively from leaf nodes to parents.
func (n *TreeNode) Rollup() int64 {
	sum := n.CalculateDirectBalance()
	for _, child := range n.Children {
		// Traverse recursively
		sum += child.Rollup()
	}
	n.RolledUpBalance = sum
	return sum
}
```

#### Balancing Assets = Liabilities + Equity (Retained Earnings Injection)

To ensure the Balance Sheet holds the accounting equation ($Assets = Liabilities + Equity$), the rollup engine dynamically computes the Net Income up to the snapshot date:

$$\text{Net Income} = \text{Revenue Balances} - \text{Expense Balances}$$

This Net Income is dynamically injected as a virtual `Retained Earnings` child node under the `Equity` hierarchy:

```go
retainedEarningsNode := &TreeNode{
	ID:              "virtual_retained_earnings",
	Code:            "3999", // Common structural code for retained earnings
	Name:            "Retained Earnings (YTD / Current Period)",
	Type:            pb.AccountType_ACCOUNT_TYPE_EQUITY,
	DirectDebit:     0,
	DirectCredit:    netIncomeUnits,
	RolledUpBalance: netIncomeUnits,
}
```

---

## 4.4 Report Handlers and API Interfaces

The gRPC server implements tenant authentication extraction, metadata sync, and SQL aggregation prior to rollup execution.

#### Directory: `backend-services/reporting/server/handler.go`

```go
package server

import (
	"context"
	"database/sql"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"github.com/mydungeon/self-accounting-microservices/backend-services/reporting/domain"
)

// ReportingServer implements the ReportingService gRPC service.
type ReportingServer struct {
	pb.UnimplementedReportingServiceServer
	db           *sql.DB
	rollupEngine domain.TreeRollupEngine
	accountCl    pb.AccountServiceClient // gRPC client to query active account definitions
}

// NewReportingServer initializes a ReportingServer.
func NewReportingServer(db *sql.DB, engine domain.TreeRollupEngine, accountCl pb.AccountServiceClient) *ReportingServer {
	return &ReportingServer{
		db:           db,
		rollupEngine: engine,
		accountCl:    accountCl,
	}
}
```

#### Multi-Tenant Security & Date Range Filtering

When a query request arrives, the handler performs the following steps:
1. Extract `org_id` from the incoming gRPC metadata context.
2. Query the `AccountService.ListAccounts` endpoint to fetch the current active Chart of Accounts metadata for the tenant, and cache them in the DuckDB `accounts` table using a batch appender (avoiding stale structures).
3. Execute the analytical aggregate query against DuckDB.

##### DuckDB Analytical Query Templates

```sql
-- 1. Trial Balance aggregation with date bounds (filtered by org_id)
SELECT 
    a.code, 
    a.name, 
    a.type,
    SUM(l.debit_units) as total_debit,
    SUM(l.credit_units) as total_credit,
    l.currency,
    ANY_VALUE(l.debit_scale) as scale
FROM entry_lines l
JOIN accounts a ON l.account_id = a.id
JOIN journal_entries je ON l.journal_entry_id = je.id
WHERE l.org_id = ?
  AND (? IS NULL OR je.posted_at >= ?)
  AND (? IS NULL OR je.posted_at <= ?)
GROUP BY a.code, a.name, a.type, l.currency
ORDER BY a.code;

-- 2. Balance Sheet / Income Statement flat aggregates query (filtered by org_id)
SELECT 
    l.account_id,
    a.code,
    a.name,
    a.type,
    a.parent_id,
    SUM(l.debit_units) as total_debit,
    SUM(l.credit_units) as total_credit,
    l.currency,
    ANY_VALUE(l.debit_scale) as scale
FROM entry_lines l
JOIN accounts a ON l.account_id = a.id
JOIN journal_entries je ON l.journal_entry_id = je.id
WHERE l.org_id = ?
  AND (? IS NULL OR je.posted_at >= ?)
  AND (? IS NULL OR je.posted_at <= ?)
GROUP BY l.account_id, a.code, a.name, a.type, a.parent_id, l.currency;
```

---

## 5. Verification & Testing Seams

To ensure the safety, accuracy, and performance of the reporting read-model:

```mermaid
graph TD
    subgraph UnitTests ["Unit Testing (Logic Seam)"]
        A[COA Tree topologies] --> B[Post-Order Traversal]
        B --> C[Verify Natural Balance signs]
        C --> D[Verify Equity Net Income Injection]
    end

    subgraph IntegrationTests ["Integration Testing (Sync Seam)"]
        E[Mock WatchJournalEntries Stream] --> F[Sync Worker Appends to DuckDB]
        F --> G[Interruption & Reconnection Checkpoint]
    end

    subgraph TenantIsolation ["Security Isolation (Isolation Seam)"]
        H[Seed Tenant A & B data] --> I[Call GetTrialBalance for Tenant A]
        I --> J{Check Tenant B Bleed}
        J -->|None| K[Pass]
    end
```

### 5.1 Unit Tests (Logic Seam)
- **Topologies**: Test hierarchies up to 5 levels deep (Asset ➔ Current Asset ➔ Cash ➔ Checking ➔ Bank Account X).
- **Scale Uniformity**: Assert math validation fails if inputs contain differing currencies (e.g. adding USD to EUR).
- **Equation Balance**: Validate that `net_assets` ($Assets - Liabilities$) equals total Equity including rolled-up Net Income.

### 5.2 Integration Tests (Sync Seam)
- **Checkpoint Resilience**: Start the worker, disconnect the mock stream provider halfway, add entries, and reconnect. Assert that the worker queries DuckDB for the highest checkpoint ID, sets it as `starting_after_id` in the next request, and receives the missing records.
- **Batching**: Verify that the flushing interval timer and batch sizes (e.g. 100 entries) commit rows correctly to disk/memory.

### 5.3 Security Isolation (Isolation Seam)
- **Cross-Tenant Assertions**: Inject separate data blocks for `Tenant A` and `Tenant B` in a shared DuckDB instance. Execute all report handlers with `Tenant A` authentication context. The output must strictly reflect `Tenant A`'s balance sheets and income statements, with zero leakage from `Tenant B` records.

### 5.4 Performance Validation (SLA)
- Seed 100,000 journal entries (with 2 to 4 entry lines each) in a test DuckDB database.
- Execute parallel query tests on `GetTrialBalance`, `GetBalanceSheet`, and `GetIncomeStatement`.
- Assert that query execution and Go tree rollups complete in less than 100ms.
