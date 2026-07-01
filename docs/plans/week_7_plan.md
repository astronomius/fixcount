# Week 7 Plan: Reporting Service (Materialized DuckDB Read-Model Stream)

This plan outlines the strategic checklist, database schemas, sync worker architecture, tree rollup algorithms, testing boundaries, and Definition of Done (DoD) for the **Week 7 Milestone** of the **Self-Accounting Microservices** project.

---

## 1. Overview & Strategy

The primary goal of the Week 7 milestone is to implement the `reporting-service` microservice. To achieve sub-100ms analytical query response times on financial statements (Trial Balance, Balance Sheet, Income Statement) without placing heavy read loads on the transactional PostgreSQL database, we will adopt a Command Query Responsibility Segregation (CQRS) pattern:

1. **Write Model**: Transactional PostgreSQL database managed by `ledger-service`.
2. **Read Model**: In-process, column-oriented **DuckDB** instance embedded within `reporting-service`.
3. **Data Replication**: A real-time gRPC stream (`WatchJournalEntries`) exposed by `ledger-service`. The `reporting-service` runs a background sync worker subscribing to this stream and writes incoming records into DuckDB using its high-speed native **Appender API**.
4. **Analytical Queries**: Programmatic tree rollup calculations in Go that consume flat aggregates from DuckDB to build hierarchical reports.
5. **Strict Multi-Tenancy**: Tenant context (`org_id`) extracted from the gRPC metadata restricts all DuckDB queries and gRPC stream updates, preventing cross-tenant leaks.

---

## 2. Directory & Workspace Layout

The `reporting-service` will be created as a new module within `backend-services/reporting`. The workspace configuration will be updated to manage it cleanly:

```mermaid
graph TD
    root["/ (Root Monorepo)"] --> proto["/proto (Protobuf Contracts)"]
    root --> backend["/backend-services"]
    root --> gowork["go.work"]

    proto --> reporting_proto["accounting/v1/reporting.proto"]
    proto --> ledger_proto["accounting/v1/ledger.proto"]

    backend --> reporting["/reporting (New Reporting Service)"]
    backend --> ledger["/ledger (Ledger Service)"]
    backend --> libs["/libs (Shared Library)"]

    reporting --> reporting_main["main.go (Bootstrap & gRPC Server)"]
    reporting --> reporting_db["reporting/db (DuckDB Adapter & Appender)"]
    reporting --> reporting_domain["reporting/domain (Tree Rollup Logic)"]
    reporting --> reporting_worker["reporting/worker (gRPC Sync Client & Buffer)"]
    reporting --> reporting_server["reporting/server (gRPC Handlers)"]

    ledger --> ledger_server["ledger/server (gRPC Handlers & Live Stream Broker)"]
```

> [!IMPORTANT]
> The new `reporting` service must be registered in the root [go.work](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/go.work) file:
> ```go
> use (
>     ./backend-services/reporting
> )
> ```

---

## 3. Step-by-Step Planning Checklist

### Phase 1: Protobuf Schema & Code Generation

- [ ] **Define Reporting Service Contract**:
  - [ ] Create [proto/accounting/v1/reporting.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/reporting.proto):
    - [ ] Define `ReportPeriod` (fields: `start_date`, `end_date`).
    - [ ] Define `TrialBalanceItem` (fields: `account_code`, `account_name`, `account_type`, `debit_amount` (`Money`), `credit_amount` (`Money`)).
    - [ ] Define `TrialBalanceReport` (fields: `items` (`repeated TrialBalanceItem`), `total_debit` (`Money`), `total_credit` (`Money`)).
    - [ ] Define `FinancialNode` (fields: `account_code`, `account_name`, `balance` (`Money`), `children` (`repeated FinancialNode`)).
    - [ ] Define `BalanceSheetReport` (fields: `assets` (`FinancialNode`), `liabilities` (`FinancialNode`), `equity` (`FinancialNode`), `net_assets` (`Money`)).
    - [ ] Define `IncomeStatementReport` (fields: `revenue` (`FinancialNode`), `expense` (`FinancialNode`), `net_income` (`Money`)).
    - [ ] Define RPC Methods under `ReportingService`:
      - [ ] `GetTrialBalance` (`GetTrialBalanceRequest` ➔ `GetTrialBalanceResponse`)
      - [ ] `GetBalanceSheet` (`GetBalanceSheetRequest` ➔ `GetBalanceSheetResponse`)
      - [ ] `GetIncomeStatement` (`GetIncomeStatementRequest` ➔ `GetIncomeStatementResponse`)
- [ ] **Verify Ledger Service Streaming Contract**:
  - [ ] Ensure [proto/accounting/v1/ledger.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/ledger.proto) has:
    - [ ] `rpc WatchJournalEntries(WatchJournalEntriesRequest) returns (stream WatchJournalEntriesResponse);`
    - [ ] `WatchJournalEntriesRequest` containing `starting_after_id` to resume state sync from a specific offset.
- [ ] **Contract Validation & Compilation**:
  - [ ] Run `buf lint` within the `proto/` directory to ensure zero style or syntax violations.
  - [ ] Run `buf format --diff` to verify formatting compliance.
  - [ ] Execute `buf generate` in the `proto/` directory to generate the Go code and gRPC interfaces for both services.

### Phase 2: Dependency Configuration & DuckDB Schema

- [ ] **Initialize the Module**:
  - [ ] Create `backend-services/reporting/go.mod` declaring `module github.com/mydungeon/self-accounting-microservices/backend-services/reporting`.
  - [ ] Add dependency to `github.com/marcboeker/go-duckdb v1.8.5` and replace root package import to link local workspaces correctly.
- [ ] **Configure Embedded DuckDB Storage**:
  - [ ] Support configuring the DuckDB connection string via environment variables (`DUCKDB_DB_PATH`).
  - [ ] Set to `:memory:` or `""` (in-memory) for testing and development, or local file path (e.g. `/data/reporting.db`) for production deployment.
- [ ] **Define Database Schema & Initialization**:
  - [ ] Implement schema bootstrap logic to run on startup:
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
  - [ ] Verify database connectivity using the `go-duckdb` connector and initialize connections.

### Phase 3: Background Sync Worker & Stream Subscription

- [ ] **Implement gRPC Live Stream Server (Ledger-Service Side)**:
  - [ ] Create the server handler for `WatchJournalEntries` in `ledger-service`.
  - [ ] **PubSub Broker**: Implement a light PubSub publisher registry inside `ledger-service`.
    - [ ] When `CreateJournalEntry` completes successfully, publish the `JournalEntry` to the broker.
  - [ ] **Streaming Logic**:
    - [ ] Fetch and stream historical journal entries starting after `starting_after_id` (using the repository's `StreamJournalEntries` method).
    - [ ] Subscribe the client to the broker to receive real-time, live journal entries.
    - [ ] Clean up broker subscriptions when the client context is canceled.
- [ ] **Implement Background Sync Worker (Reporting-Service Side)**:
  - [ ] Implement background sync daemon `worker.go` that launches on service startup.
  - [ ] **Checkpoint Query**: On startup or reconnection, query DuckDB to find the highest checkpoint `posted_at`/`id` to determine where replication left off:
    ```sql
    SELECT id FROM journal_entries ORDER BY posted_at DESC, id DESC LIMIT 1;
    ```
  - [ ] Connect to `LedgerService.WatchJournalEntries` gRPC client, passing the checkpoint ID as `starting_after_id`.
  - [ ] **Native Appender Bulk Insertion & Batch Buffering**:
    - [ ] Buffer received entries in memory (e.g. max 100 entries or 100ms flush timeout) to optimize performance.
    - [ ] On batch flush, open a DuckDB transaction.
    - [ ] Obtain connection driver details and create appenders using `duckdb.NewAppenderFromConn`.
    - [ ] Batch append `journal_entries` and `entry_lines` records, then commit the transaction.
  - [ ] **Resilience & Backoff**:
    - [ ] Wrap the streaming loop with reconnection logic.
    - [ ] On stream interruption or initial connection failure, execute exponential backoff (e.g., 500ms initial wait, doubling up to a maximum of 30 seconds).
    - [ ] Re-query the database checkpoint on reconnect to ensure no duplicate writes or missed intervals.

### Phase 4: Financial Report Calculations & Tree Rollup Algorithm

- [ ] **Data Fetching Queries**:
  - [ ] **Chart of Accounts Synchronization**:
    - [ ] To prevent stale metadata (like modified account names or codes), query `AccountService.ListAccounts` via gRPC for the current `org_id` context.
    - [ ] Bulk upsert accounts into local DuckDB `accounts` cache prior to rollup execution.
  - [ ] **Trial Balance Flat Aggregate Query**:
    - [ ] Aggregate transaction lines grouped by account code (with `org_id` constraint and date bounds).
  - [ ] **Balance Sheet / Income Statement Flat Balances Query**:
    - [ ] Retrieve debit and credit aggregates up to `balance_date` (Balance Sheet) or within `ReportPeriod` (Income Statement).
- [ ] **Go Hierarchical Tree Rollup Algorithm**:
  - [ ] Build a temporary in-memory map of `AccountID` to node structure:
    ```go
    type RollupNode struct {
        Code         string
        Name         string
        Type         pb.AccountType
        DirectDebit  int64
        DirectCredit int64
        Children     []*RollupNode
        ParentID     string
    }
    ```
  - [ ] Iterate through fetched accounts to build the tree relations. For any node with a non-empty `ParentID`, append it to the parent's `Children` list.
  - [ ] Identify root nodes. To map to the protobuf structure, dynamically create virtual category root nodes:
    - [ ] Balance Sheet Roots: `Assets`, `Liabilities`, `Equity`.
    - [ ] Income Statement Roots: `Revenue`, `Expense`.
  - [ ] **Post-Order Traversal Rollup**:
    - [ ] Implement a recursive function to roll up child balances to their parent.
    - [ ] **Direct Balance Calculation Rules**:
      - [ ] `Asset` & `Expense`: `balance = DirectDebit - DirectCredit`
      - [ ] `Liability`, `Equity`, & `Revenue`: `balance = DirectCredit - DirectDebit`
    - [ ] **Rollup Formula**:
      $$\text{balance}(node) = \text{direct\_balance}(node) + \sum_{c \in children} \text{balance}(c)$$
  - [ ] **Retained Earnings / Income Statement Rollup**:
    - [ ] Since the Balance Sheet must balance ($Assets = Liabilities + Equity$), dynamically calculate net income (Revenue - Expense) up to the `balance_date` and roll it into the Equity section (e.g., as a dynamic "Retained Earnings" child node under Equity).
  - [ ] **Scale & Decimal Arithmetic Rules**:
    - [ ] Ensure all mathematical operations verify currency compliance (e.g. matching ISO codes) and enforce scale uniformity.
    - [ ] Convert integer representation back to gRPC `Money` structure for final output.

### Phase 5: Testing Boundaries & Verification

- [ ] **Unit Tests (Logic Seams)**:
  - [ ] Write unit tests for the hierarchical rollup algorithm.
  - [ ] Test multiple tree topologies (e.g. linear chain, broad shallow trees, deep nested structures up to 5 levels).
  - [ ] Assert that child node balances sum up correctly to parents.
  - [ ] Validate signs: verify that debit-balance account types (Assets/Expenses) and credit-balance account types (Liabilities/Equity/Revenue) aggregate correctly.
- [ ] **Integration Tests (Sync Seam)**:
  - [ ] Configure a mock `WatchJournalEntries` stream provider.
  - [ ] Start the sync worker against an in-memory DuckDB instance.
  - [ ] Stream journal entries into the worker and verify they are correctly appended to the DuckDB tables.
  - [ ] Test disconnection resilience: shut down the stream provider, register more entries, restart the stream, and assert that the worker resumes from the correct checkpoint ID and catches up.
- [ ] **Report Generation Isolation Seam**:
  - [ ] Seed separate financial lines for `Tenant A` and `Tenant B` in the local DuckDB instance.
  - [ ] Execute report handlers (`GetTrialBalance`, `GetBalanceSheet`, `GetIncomeStatement`) under the context of `Tenant A`.
  - [ ] Assert that no balances from `Tenant B` bleed into the reports.
- [ ] **Performance Validation**:
  - [ ] Seed 100,000 journal entry lines using the Appender API.
  - [ ] Measure report query latencies and assert they complete in under 100ms.

---

## 4. Definition of Done (DoD)

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **Contracts** | `ReportingService` defined and `LedgerService` updated with stream handlers | `buf lint` passes; Go gRPC code compiles cleanly in the monorepo |
| **Database Setup** | DuckDB tables initialized; database connection details configured via env variables | Startup logs verify successful DuckDB setup and table creation |
| **Sync Worker** | Background worker streams, buffers, and appends journal entries into DuckDB | Integration tests assert database rows match streamed journal entries |
| **Resilience** | Disconnections lead to exponential backoff and checkpoint-based catch-up | Tests verify worker resumes from `starting_after_id` matching last local record |
| **Hierarchical Rollup** | Programmatic recursive calculations build correct account hierarchies | Unit tests assert correct rolled-up balances for complex Chart of Accounts structures |
| **Strict Multi-Tenancy** | Isolation of reports and data by `org_id` context | Security integration tests verify `Tenant A` queries never return `Tenant B` data |
| **Performance SLA** | Fast processing of analytical financial queries | Performance tests verify reporting endpoints resolve in $< 100ms$ with 100k lines |
| **Monorepo Build** | Entire project compiles cleanly | `go build ./...` from the workspace root exits with 0 |

---

## 5. Out of Scope

To ensure a targeted and high-quality implementation of the reporting read-model:
- **Multi-Currency Rollups**: Dynamic currency conversion during report calculation is out of scope. Reports will assume currency compliance matches the organization's settings.
- **Historical Modifications**: Modification of past journal entries is out of scope (records are immutable; corrections are posted via reversing journal entries).
- **Taxation Calculations**: Computation of Sales Tax, VAT, or GST is handled by transaction-level services and is not recalculated here.
