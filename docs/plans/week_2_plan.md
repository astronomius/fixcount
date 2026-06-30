# Week 2 Plan: Ledger Service Engine & DuckDB OLAP Benchmark

This plan outlines the strategic checklist, database migrations, domain validation rules, benchmarking frameworks, testing boundaries, and Definition of Done (DoD) for the **Week 2 Milestone** of the **Self-Accounting Microservices** project.

---

## 1. Overview & Strategy

The primary goal of Week 2 is to implement the core financial ledger engine with double-entry constraints and evaluate our analytical database choice (DuckDB) for high-performance reporting. 

This milestone guarantees:
- A standardized gRPC interface (`LedgerService`) for writing and streaming journal entries.
- A local relational storage backend using PostgreSQL (managed via docker-compose) with strict transactional constraints.
- An absolute domain validation layer ensuring zero mathematical imbalances or multi-tenant leaks.
- A performance spike validating that DuckDB can ingest and aggregate 500K transaction lines in sub-100ms speeds.

---

## 2. Directory & Workspace Layout

To maintain consistency with the workspace structure established in Week 1, the new components will be organized as follows:

```mermaid
graph TD
    root["/ (Root Monorepo)"] --> proto["/proto (Protobuf Contracts)"]
    root --> backend["/backend-services"]
    root --> compose["docker-compose.yml"]

    proto --> ledger_proto["accounting/v1/ledger.proto"]
    
    backend --> ledger["/ledger (Ledger Microservice)"]
    backend --> libs["/libs (Shared Go Libraries)"]
    
    ledger --> ledger_db["ledger/db (Migrations & Repository)"]
    ledger --> ledger_domain["ledger/domain (Validation Engine)"]
    ledger --> ledger_server["ledger/server (gRPC Handlers)"]
    
    libs --> duckdb_bench["libs/duckdb-benchmark (Performance Spike)"]
```

> [!NOTE]
> All new database models and migrations will be placed in the `/backend-services/ledger/db` directory, and the performance spike will reside inside `/backend-services/libs/duckdb-benchmark` which is already wired into the root `go.work` workspace file.

---

## 3. Step-by-Step Planning Checklist

### Phase 1: Protobuf Schema & Code Generation
- [ ] **Create Ledger Service Proto Contract**:
  - [ ] Write `proto/accounting/v1/ledger.proto` defining the `LedgerService` with two key RPC endpoints:
    - [ ] `CreateJournalEntry` (unary transaction entry execution).
    - [ ] `WatchJournalEntries` (streaming journal entries feed for auditors and caches).
  - [ ] Add the following message schemas:
    - [ ] `CreateJournalEntryRequest` containing `OrgContext` and `JournalEntry`.
    - [ ] `CreateJournalEntryResponse` returning the successfully created `JournalEntry`.
    - [ ] `WatchJournalEntriesRequest` containing `OrgContext` and a `starting_after_id` pagination cursor.
    - [ ] `WatchJournalEntriesResponse` wrapping the streamed `JournalEntry`.
- [ ] **Contract Validation & Formatting**:
  - [ ] Run `buf lint` within the `proto/` directory to ensure zero style or syntax violations.
  - [ ] Run `buf format --diff` to verify compliance with formatting rules.
- [ ] **Generate Go Code**:
  - [ ] Execute `buf generate` in the `proto/` directory.
  - [ ] Confirm generation of `proto/accounting/v1/ledger.pb.go` and `proto/accounting/v1/ledger_grpc.pb.go`.
  - [ ] Ensure root workspace compiles cleanly with the new generated structs.

### Phase 2: Local PostgreSQL Infrastructure Setup
- [ ] **Docker-Compose Configuration**:
  - [ ] Create a root `docker-compose.yml` to provision a local PostgreSQL instance.
  - [ ] Configure database parameters:
    - [ ] Image: `postgres:16-alpine`.
    - [ ] Ports: `5432:5432`.
    - [ ] Volumes: Named volume `pgdata` for persistence.
    - [ ] Healthcheck: Add pg_isready check to guarantee database availability before starting dependent services.
- [ ] **Database Migrations Definition**:
  - [ ] Establish a migrations directory at `backend-services/ledger/db/migrations`.
  - [ ] **Migration 1 (Up/Down)**: Create `journal_entries` table:
    - [ ] Schema fields: `id` (UUID or Text, Primary Key), `org_id` (Varchar, indexed), `date` (Timestamp with timezone), `memo` (Text), `created_at` (Timestamp with timezone, defaults to `now()`).
  - [ ] **Migration 2 (Up/Down)**: Create `entry_lines` table:
    - [ ] Schema fields: `id` (UUID, Primary Key), `journal_entry_id` (FK to `journal_entries` with cascade delete), `account_id` (Varchar, indexed), `debit_amount` (BigInt), `credit_amount` (BigInt), `currency` (Varchar), `scale` (Integer).
- [ ] **Infrastructure Verification**:
  - [ ] Start PostgreSQL container (`docker compose up -d`).
  - [ ] Connect locally and execute migrations to verify table creation, indexing, and constraint enforcement.

### Phase 3: Domain Validation Engine
- [ ] **Validation Engine Implementation**:
  - [ ] Create a dedicated domain module in `backend-services/ledger/domain/validator.go`.
  - [ ] Implement the following validation rules to process incoming `JournalEntry` payloads:
    - [ ] **Multi-Line Check**: Enforce that a transaction contains `len(lines) >= 2`.
    - [ ] **Single Leg Rule**: For every line, verify that exactly one of `debit` or `credit` is populated (i.e. `debit != nil` XOR `credit != nil`). The opposing field must be nil or empty.
    - [ ] **No Negatives**: Verify all amount values inside `debit` and `credit` Money objects are strictly positive (`> 0`).
    - [ ] **Tenant Cohesion**: Enforce multi-tenancy boundaries. Assert that the `org_id` on the parent `JournalEntry` and the `org_id` fields inside the request's `OrgContext` match exactly.
    - [ ] **Mathematical Balance**: Ensure debits equal credits:
      - [ ] All lines must share the exact same `currency` (multi-currency transactions are out of scope).
      - [ ] All lines must share the exact same `scale` (monetary precision decimal scaling).
      - [ ] Enforce that:
        $$\sum_{i} \text{lines}[i].\text{debit.amount} == \sum_{j} \text{lines}[j].\text{credit.amount}$$

### Phase 4: PostgreSQL Ledger Storage Engine (ACID Transactions)
- [ ] **Repository Layer Design**:
  - [ ] Establish repository files in `backend-services/ledger/db/repository.go`.
  - [ ] Define helper functions to open connection pools using `database/sql` or `pgx`.
- [ ] **Transaction Execution Logic**:
  - [ ] Implement `SaveJournalEntry(ctx, tx, entry)` inside the repository.
  - [ ] Enforce ACID boundaries by executing all operations inside a single database transaction:
    1. Begin transaction.
    2. Write the record to `journal_entries`.
    3. Write all matching `entry_lines` records referencing the new `journal_entry_id`.
    4. Commit transaction if all writes succeed; Rollback immediately on any SQL or driver error.

### Phase 5: DuckDB OLAP Benchmark Spike
- [ ] **Benchmark Runner Scaffolding**:
  - [ ] Create directory `backend-services/libs/duckdb-benchmark`.
  - [ ] Initialize standard `go.mod` (if separate, or include dependencies in `backend-services/libs/go.mod`).
  - [ ] Install `go-duckdb` CGO driver (`github.com/marcboeker/go-duckdb`).
- [ ] **Synthetic Data Generator**:
  - [ ] Write a high-performance concurrent generator producing 500,000 synthetic double-entry lines (250,000 balanced journal entries).
  - [ ] Distribute these entries across a randomized range of 100 IFRS account codes (e.g. Assets `1xxx`, Liabilities `2xxx`, Revenues `4xxx`, Expenses `5xxx`) and 5 multi-tenant organization IDs.
- [ ] **In-Memory and File-Backed Storage Setup**:
  - [ ] Configure DuckDB driver connection strings for both local file storage and in-memory databases.
  - [ ] Track total disk size of the generated `.duckdb` database.
- [ ] **OLAP Reporting Aggregations**:
  - [ ] Implement Trial Balance aggregates:
    ```sql
    SELECT account_id, SUM(debit_amount) - SUM(credit_amount) AS balance 
    FROM entry_lines 
    GROUP BY account_id;
    ```
  - [ ] Implement P&L calculations:
    ```sql
    SELECT SUM(debit_amount) - SUM(credit_amount) AS net_income 
    FROM entry_lines 
    WHERE account_id LIKE '4%' OR account_id LIKE '5%';
    ```
- [ ] **Performance Benchmarking**:
  - [ ] Track, output, and assert:
    - [ ] Ingestion speed (records/second).
    - [ ] Aggregation query latency (must target `< 100ms` for 500K lines).
    - [ ] CPU and RAM footprint during execution.

### Phase 6: Testing Seams & Verification
- [ ] **Unit Tests (Logic Seam)**:
  - [ ] Create `backend-services/ledger/domain/validator_test.go`.
  - [ ] Write table-driven unit tests spanning all domain validation edge cases:
    - [ ] Valid balanced multi-line entries (assert pass).
    - [ ] Unbalanced entries (debits $\neq$ credits) (assert error).
    - [ ] Single leg rule violations (both populated or neither populated) (assert error).
    - [ ] Negative amounts inside debit or credit (assert error).
    - [ ] Mismatched organization context (assert error).
- [ ] **Integration Tests (Database Seam)**:
  - [ ] Setup `backend-services/ledger/db/repository_test.go`.
  - [ ] Programmatically connect to a running local PostgreSQL instance (or use `testcontainers-go`).
  - [ ] Execute migrations before test launch.
  - [ ] Assert transaction rollbacks:
    - [ ] Attempt to save a valid journal entry, but trigger a database write constraint failure on the lines (e.g. invalid UUID FK reference) and assert that zero rows are persisted in `journal_entries`.
- [ ] **Performance Tests (Benchmark Seam)**:
  - [ ] Create a benchmark test `benchmark_test.go` in the duckdb runner directory to verify that the benchmark aggregations execute in `< 100ms` under standard CI/CD and local environments.

---

## 4. Definition of Done (DoD)

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **Contracts** | `LedgerService` contract exists in `ledger.proto` and code compiles cleanly | `buf lint` passes; `go build ./proto/...` compiles without error |
| **Database Setup** | `docker-compose.yml` configures PostgreSQL 16 and databases are up and running | `docker compose ps` shows healthy postgres instance |
| **Migrations** | Migrations successfully initialize schema for `journal_entries` and `entry_lines` | Execution of migrations creates tables; verifying schemas manually via client |
| **Validations** | Domain validations cover all five strict core accounting constraints | Unit tests in `validator_test.go` run and pass with `go test` |
| **Transactions** | Database inserts are atomic, ensuring journal entry metadata and lines commit or rollback together | Integration tests in `repository_test.go` confirm rollback behaviors |
| **DuckDB Spike** | Benchmark aggregates 500,000 synthetic entry legs in less than 100ms | Running `duckdb-benchmark` binary prints output showing query latency `< 100ms` |
| **Workspace Integration**| Workspace compiles and packages execute without path resolution conflicts | Root `go build ./...` completes with exit code `0` |

---

## 5. Out of Scope for Week 2

To maintain focus on core storage, validations, and aggregation performance, the following items are deferred:
- Integration of actual Account Code validations against the `account-service` database (codes are validated structurally for now).
- HTTP REST API routing or translation layers (no gRPC-gateway integration or REST endpoints yet).
- Integrating user authentication (e.g. JWT parsers) to fill out the user role/id fields inside `OrgContext`.
- Next.js frontend UI pages or charts rendering ledger transactions.
- Handling multi-currency entries (all transaction legs in a single journal entry must use matching ISO currency codes).
