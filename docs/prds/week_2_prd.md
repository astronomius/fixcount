# PRD: Week 2 — Ledger Service Engine & DuckDB OLAP Benchmark

## Problem Statement

As a user of a double-entry ledger, I need absolute assurance that every transaction is balanced (debits equal credits) and securely stored under my multi-tenant organization boundary. As a developer, I need to validate that our choice of DuckDB can scale to aggregate hundreds of thousands of transactions in sub-100ms before we invest in building out full reporting views.

## Solution

Build the core double-entry engine inside the `ledger-service` module, exposing a gRPC interface for recording journal entries with strict accounting validations (balanced debits/credits, multi-tenant alignment, positive values). Additionally, create a standalone validation spike benchmarking DuckDB aggregation performance at scale (500K transactions).

## User Stories

1. As a tenant administrator, I want to create a new double-entry journal entry via gRPC, so that I can record financial transactions.
2. As a ledger controller, I want the ledger engine to reject any journal entry where total debits do not equal total credits, so that we prevent mathematical imbalances in our books.
3. As a ledger controller, I want the ledger engine to reject transactions with negative numbers, so that all entries adhere to standard accounting adjustment conventions.
4. As an auditor, I want to ensure every entry line in a transaction has a valid account code, organization context, and precise scale, so that transaction legs remain structurally valid.
5. As a developer, I want a PostgreSQL database schema containerized locally for ledger storage, so that I can verify persistent ACID transaction execution.
6. As a performance engineer, I want to run a local benchmark aggregating 500K entries in DuckDB, so that we can verify DuckDB's suitability for real-time OLAP reporting.

## Implementation Decisions

### gRPC Contract Extensions (`proto/accounting/v1/ledger.proto`)
Introduce a new proto file specifically for ledger operations, declaring the service interface:

```protobuf
syntax = "proto3";

package accounting.v1;

import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

service LedgerService {
  rpc CreateJournalEntry (CreateJournalEntryRequest) returns (CreateJournalEntryResponse);
  rpc WatchJournalEntries (WatchJournalEntriesRequest) returns (stream WatchJournalEntriesResponse);
}

message CreateJournalEntryRequest {
  OrgContext context = 1;
  JournalEntry entry = 2;
}

message CreateJournalEntryResponse {
  JournalEntry entry = 1;
}

message WatchJournalEntriesRequest {
  OrgContext context = 1;
  string starting_after_id = 2; // Sync cursor
}

message WatchJournalEntriesResponse {
  JournalEntry entry = 1;
}
```

### Ledger Service Layout (`/backend-services/ledger`)
- Configure connection to PostgreSQL database.
- Run table migration schemas:
  - `journal_entries`: `id` (uuid/text, PK), `org_id` (varchar, index), `date` (timestamp), `memo` (text), `created_at` (timestamp).
  - `entry_lines`: `id` (uuid, PK), `journal_entry_id` (FK referencing `journal_entries`), `account_id` (varchar), `debit_amount` (bigint), `credit_amount` (bigint), `currency` (varchar), `scale` (integer).
- Implement transactional inserts: insert journal entry metadata and all entry lines in a single database transaction.

### Domain Validation Logic
Every journal entry request is subject to the following validation pipeline before writing to the database:
1. **Multi-Line Check**: A transaction must contain at least 2 entry lines.
2. **Mathematical Balance**: Sum of `lines[*].debit.amount` must exactly equal Sum of `lines[*].credit.amount` (assuming matched currency and scale).
3. **No Negatives**: All amounts must be `> 0`.
4. **Tenant Cohesion**: The `org_id` on the `JournalEntry` and all nested `EntryLine` records must exactly match the `org_id` inside the request's `OrgContext`.
5. **Single Leg Rule**: For each line, exactly one of `debit` or `credit` must be set (not both, and not neither).

### DuckDB OLAP Benchmark Spike (`/libs/duckdb-benchmark`)
- Setup an isolated benchmark runner in Go.
- Create an in-memory or file-backed DuckDB database connection using the `go-duckdb` driver.
- Generate 500K synthetic double-entry lines.
- Execute basic SQL aggregations representing Trial Balance calculations and P&L sums.
- Assert and print metrics: total insert time, memory footprints, and aggregation latency.

## Testing Decisions

### Seam Testing Approach
1. **Unit Tests (Logic Seam)**:
   - Expose validation logic as a testable module in `ledger-service` (`validator_test.go`).
   - Run tests covering all invalid entry cases: unbalanced entries, single-leg lines, negative numbers, mismatched org IDs.
2. **Integration Tests (Database Seam)**:
   - Use `testcontainers-go` or local docker network to spin up a PostgreSQL instance, insert a valid entry, and assert persistent database state.
3. **DuckDB Performance Seam**:
   - Verify that the benchmark aggregates 500,000 entries under 100 milliseconds.

## Out of Scope

- Integrating real account code checks from the `account-service` database (stubs/mock validation for now).
- Serving actual UI features in Next.js or wiring REST endpoints inside `api-gateway` (deferred to Week 8).
- Multi-currency conversions (all transactions in the same entry must share the same currency for now).
