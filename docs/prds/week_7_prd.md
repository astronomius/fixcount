# PRD: Week 7 — Reporting Service (Materialized DuckDB Read-Model Stream)

## Problem Statement

Generating financial statements (Trial Balance, Balance Sheet, Income Statement) on demand can be slow and resource-intensive when querying transactional PostgreSQL databases directly. Complex hierarchical queries, date filtering, and currency aggregation require scanning millions of transaction lines, which slows down user interfaces and puts a high load on transactional tables.

## Solution

Build the `reporting-service` microservice, which subscribes to a real-time gRPC stream of journal entries from the `ledger-service` and aggregates them into an in-process, high-performance **DuckDB** instance. DuckDB acts as a materialized read-model, allowing complex financial queries and aggregations to run in constant time ($< 100ms$). Enforce multi-tenancy by filtering DuckDB analytics queries using the tenant ID (`org_id`) extracted from the gRPC request context.

## User Stories

1. As an accountant, I want to retrieve a Trial Balance report for my organization, so that I can verify total debits equal total credits for a given date range.
2. As a business owner, I want to retrieve a Balance Sheet, so that I can see the hierarchical breakdown of our Assets, Liabilities, and Equity.
3. As a financial analyst, I want to retrieve an Income Statement, so that I can view our Net Income derived from Revenues and Expenses over a specific fiscal period.
4. As a tenant administrator, I want to ensure my financial reports are calculated dynamically and return in under 100ms, even if the general ledger contains hundreds of thousands of entries.
5. As a security officer, I want my financial reports to be strictly isolated by my tenant context `org_id`, preventing any cross-tenant data leaks.

## Implementation Decisions

### gRPC Contract Extensions

#### Reporting Service Contract (`proto/accounting/v1/reporting.proto`)
Create `reporting.proto` to specify financial statement reporting endpoints:

```protobuf
syntax = "proto3";

package accounting.v1;

import "google/protobuf/timestamp.proto";
import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

message ReportPeriod {
  google.protobuf.Timestamp start_date = 1;
  google.protobuf.Timestamp end_date = 2;
}

message TrialBalanceItem {
  string account_code = 1;
  string account_name = 2;
  AccountType account_type = 3;
  Money debit_amount = 4;
  Money credit_amount = 5;
}

message TrialBalanceReport {
  repeated TrialBalanceItem items = 1;
  Money total_debit = 2;
  Money total_credit = 3;
}

message FinancialNode {
  string account_code = 1;
  string account_name = 2;
  Money balance = 3;
  repeated FinancialNode children = 4;
}

message BalanceSheetReport {
  FinancialNode assets = 1;
  FinancialNode liabilities = 2;
  FinancialNode equity = 3;
  Money net_assets = 4; // Assets - Liabilities
}

message IncomeStatementReport {
  FinancialNode revenue = 1;
  FinancialNode expense = 2;
  Money net_income = 3; // Revenue - Expense
}

service ReportingService {
  rpc GetTrialBalance (GetTrialBalanceRequest) returns (GetTrialBalanceResponse);
  rpc GetBalanceSheet (GetBalanceSheetRequest) returns (GetBalanceSheetResponse);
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

#### gRPC Stream Subscription in `LedgerService`
Ensure `proto/accounting/v1/ledger.proto` has the stream definition:
```protobuf
service LedgerService {
  ...
  rpc WatchJournalEntries (WatchJournalEntriesRequest) returns (stream WatchJournalEntriesResponse);
}

message WatchJournalEntriesRequest {
  OrgContext context = 1; // Optional, can filter on server, or subscribe to all for global replication
}

message WatchJournalEntriesResponse {
  JournalEntry journal_entry = 1;
}
```

### In-Process DuckDB Schema
`reporting-service` runs an in-process DuckDB column store. On startup, it creates the local tables:
```sql
CREATE TABLE IF NOT EXISTS accounts (
    id VARCHAR PRIMARY KEY,
    org_id VARCHAR NOT NULL,
    code VARCHAR NOT NULL,
    name VARCHAR NOT NULL,
    type INTEGER NOT NULL,
    parent_id VARCHAR
);

CREATE TABLE IF NOT EXISTS journal_entries (
    id VARCHAR PRIMARY KEY,
    org_id VARCHAR NOT NULL,
    memo VARCHAR NOT NULL,
    posted_at TIMESTAMP NOT NULL
);

CREATE TABLE IF NOT EXISTS entry_lines (
    id VARCHAR PRIMARY KEY,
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

### Real-Time Sync Sync Worker
1. On start, `reporting-service` initializes a background worker that calls `LedgerService.WatchJournalEntries`.
2. The worker reads the journal entry stream.
3. For each received entry, it uses the native **DuckDB Appender API** (`duckdb.NewAppenderFromConn`) to execute bulk inserts of headers and lines into the local memory store.
4. **Resiliency**: If the stream disconnects, the worker automatically retries connection with exponential backoff. On reconnection, it queries the highest `posted_at` timestamp from DuckDB and requests ledger updates starting from that checkpoint to catch up.

### Financial Report Calculations (SQL Aggregates)
Queries are executed against DuckDB, filtered strictly by the tenant's `org_id` context:

#### 1. Trial Balance Calculation
```sql
SELECT 
    a.code, a.name, a.type,
    SUM(l.debit_units) as total_debit,
    SUM(l.credit_units) as total_credit
FROM entry_lines l
JOIN accounts a ON l.account_id = a.id
WHERE l.org_id = $1
GROUP BY a.code, a.name, a.type
ORDER BY a.code;
```

#### 2. Hierarchical Report Building
To construct hierarchical reports (Balance Sheet and Income Statement), the reporting service queries the flat account balances, retrieves the Chart of Accounts tree structure, and programmatically rolls up sub-account balances into parent nodes using a tree traversal algorithm in Go.

## Testing Decisions

### Seam Testing Approach
1. **Unit Tests (Logic Seam)**:
   - Verify the tree rollup algorithm in Go: given a list of parent-child accounts and their balances, verify parent nodes sum up child balances correctly.
2. **Integration Tests (DuckDB Sync Seam)**:
   - Configure a mock ledger stream generator that publishes entries.
   - Start the sync worker, feed entries into the stream, and assert they are correctly written to the local DuckDB tables.
3. **Report Generation Isolation Seam**:
   - Seed data for `Tenant A` and `Tenant B` in DuckDB.
   - Query reports scoped to `Tenant A` and assert that no calculations bleed from `Tenant B`.
   - Verify that all reports complete in under 100ms.

## Out of Scope

- Historical modifications of ledger records (all journal entries are immutable once written; adjustments are made via reversing entries).
- Multi-currency rollups (reports are generated using the currency matching the organization's settings).
