# Week 3 Plan: Chart of Accounts Service & IFRS Seeding Engine

This plan outlines the strategic checklist, database migrations, hierarchical domain validation rules, IFRS seeding engine, testing boundaries, and Definition of Done (DoD) for the **Week 3 Milestone** of the **Self-Accounting Microservices** project.

---

## 1. Overview & Strategy

The primary goal of Week 3 is to implement the Chart of Accounts (COA) microservice (`account-service`). This service establishes a compliant financial structure for new tenant organizations and allows accountants to manage hierarchical ledgers without introducing structural anomalies, duplicate account codes, or circular dependency loops.

This milestone guarantees:
- A standardized gRPC interface (`AccountService`) for managing account hierarchies.
- Relational schema changes implementing self-referencing hierarchy boundaries (`parent_id`) with strict deletion restraints.
- A robust hierarchy validation layer containing a cycle-detection algorithm using recursive Common Table Expressions (CTEs) or database/logic validations.
- An automated bootstrapping/seeding engine initializing a tenant with standard IFRS accounts.
- Complete testing coverage across mock logic seams and containerized/local PostgreSQL integrations.

---

## 2. Directory & Workspace Layout

To maintain consistency with the layout of previous milestones, the Chart of Accounts components will be organized as follows:

```mermaid
graph TD
    root["/ (Root Monorepo)"] --> proto["/proto (Protobuf Contracts)"]
    root --> backend["/backend-services"]
    root --> compose["docker-compose.yml"]

    proto --> account_proto["accounting/v1/account.proto"]
    proto --> core_proto["accounting/v1/core.proto"]
    
    backend --> account["/account (Account Microservice)"]
    
    account --> account_db["account/db (Migrations & Repository)"]
    account --> account_domain["account/domain (Validations & Seeding Engine)"]
    account --> account_server["account/server (gRPC Handlers)"]
```

> [!NOTE]
> All new database schema migrations will be located in the `/backend-services/account/db/migrations` directory, and the core implementation will hook directly into the main entrypoint at `/backend-services/account/main.go`.

---

## 3. Step-by-Step Planning Checklist

### Phase 1: Protobuf Schema & Code Generation
- [ ] **Create Account Service Proto Contract**:
  - [ ] Write `proto/accounting/v1/account.proto` declaring the `AccountService` and respective RPC endpoints:
    - [ ] `CreateAccount` (Creates a new ledger account).
    - [ ] `GetAccount` (Retrieves an account by its unique identifier).
    - [ ] `UpdateAccount` (Updates mutable account details and hierarchy).
    - [ ] `DeleteAccount` (Removes an account, preventing orphaned structures).
    - [ ] `ListAccounts` (Retrieves a flat list of accounts, optionally filtered by `AccountType`).
    - [ ] `SeedDefaultAccounts` (Bootstraps standard IFRS template).
  - [ ] Verify standard request and response message types map cleanly to `OrgContext` and `Account` structs imported from `accounting/v1/core.proto`.
- [ ] **Contract Validation & Formatting**:
  - [ ] Run `buf lint` within the `proto/` directory to ensure zero style or syntax violations.
  - [ ] Run `buf format --diff` to verify formatting compliance.
- [ ] **Generate Go Code**:
  - [ ] Execute `buf generate` in the `proto/` directory.
  - [ ] Confirm generation of `proto/accounting/v1/account.pb.go` and `proto/accounting/v1/account_grpc.pb.go`.
  - [ ] Verify compilation of the generated files with root dependencies.

### Phase 2: Local PostgreSQL Schema Changes
- [ ] **Database Migrations Definition**:
  - [ ] Establish a migrations directory at `backend-services/account/db/migrations`.
  - [ ] **Migration 1 (Up/Down)**: Create `accounts` table:
    - [ ] Schema fields:
      - [ ] `id`: UUID (Primary Key).
      - [ ] `org_id`: Varchar, indexed (represents the tenant organization).
      - [ ] `code`: Varchar, indexed (IFRS numeric code, e.g., "1000", "2000").
      - [ ] `name`: Varchar.
      - [ ] `type`: Varchar or Integer (storing `AccountType` mapping).
      - [ ] `parent_id`: UUID, self-referencing FK pointing to `accounts(id)`.
      - [ ] `created_at`: Timestamp with timezone (default to `now()`).
      - [ ] `updated_at`: Timestamp with timezone (default to `now()`).
    - [ ] Constraints:
      - [ ] Unique constraint: `UNIQUE(org_id, code)` to prevent code duplicates within the same tenant organization.
      - [ ] Restrict delete: `FOREIGN KEY (parent_id) REFERENCES accounts(id) ON DELETE RESTRICT` to prevent orphaned child accounts.
- [ ] **Infrastructure Integration**:
  - [ ] Run the local PostgreSQL instance via the root `docker-compose.yml`.
  - [ ] Execute the migrations locally and verify index and constraint creation.

### Phase 3: Hierarchical Domain Validation Engine
- [ ] **Account Code Structure & Duplicates Validation**:
  - [ ] Implement format checks in `backend-services/account/domain/validator.go` enforcing that codes contain only numeric characters (e.g. "1000", "2000").
  - [ ] Implement unique code checks at the application/repository boundary to preempt DB-level failures and return a clear gRPC error code (`codes.AlreadyExists`).
- [ ] **Multi-Tenant Boundary Cross-Check**:
  - [ ] For operations modifying parent-child relationships, verify that both child and parent accounts belong to the exact same `org_id` (prevent cross-tenant hijacking).
- [ ] **Circular Dependency Detection (Cycle Prevention)**:
  - [ ] Implement a validation rule checking for loops prior to creating or updating accounts.
  - [ ] **SQL Recursive CTE Implementation**:
    - [ ] Create a repository check executing a recursive query to find if the child ID (`X`) is an ancestor of the proposed parent ID (`P`):
      ```sql
      WITH RECURSIVE ancestors AS (
          SELECT id, parent_id 
          FROM accounts 
          WHERE id = $1 -- Proposed parent_id (P)
          UNION ALL
          SELECT a.id, a.parent_id 
          FROM accounts a 
          INNER JOIN ancestors an ON a.id = an.parent_id
      )
      SELECT EXISTS (
          SELECT 1 FROM ancestors WHERE id = $2 -- Child ID to check (X)
      );
      ```
    - [ ] If the query returns `true`, reject the request with a `codes.FailedPrecondition` error.
- [ ] **Deletion Safeguards**:
  - [ ] Block account deletion if sub-accounts exist (enforce structural integrity programmatically and via SQL foreign key constraints).

### Phase 4: Seeding Engine (IFRS Templates)
- [ ] **Seeding Configuration**:
  - [ ] Define the static list of 13 standard IFRS accounts in `backend-services/account/domain/seeding.go`:
    - [ ] **Assets (1000-1999)**:
      - [ ] `1000` Cash & Cash Equivalents
      - [ ] `1200` Accounts Receivable
      - [ ] `1500` Inventory
    - [ ] **Liabilities (2000-2999)**:
      - [ ] `2000` Accounts Payable
      - [ ] `2200` Accrued Expenses
    - [ ] **Equity (3000-3999)**:
      - [ ] `3000` Share Capital
      - [ ] `3500` Retained Earnings
    - [ ] **Revenue (4000-4999)**:
      - [ ] `4000` Sales Revenue
      - [ ] `4200` Other Income
    - [ ] **Expenses (5000-5999)**:
      - [ ] `5000` Cost of Goods Sold (COGS)
      - [ ] `5100` Salary & Wages
      - [ ] `5200` Rent Expense
      - [ ] `5300` Utilities Expense
- [ ] **Idempotent Bootstrapping Execution**:
  - [ ] Implement `SeedDefaultAccounts(ctx, org_id)` execution flow:
    - [ ] Check if the tenant organization already has accounts.
    - [ ] If empty, insert the 13 IFRS template records inside a single transaction to guarantee atomic initialization.
    - [ ] If records already exist, perform a no-op or return the existing accounts cleanly (preventing duplicate insertion errors).

### Phase 5: Testing Seams & Verification
- [ ] **Unit Tests (Logic Seam)**:
  - [ ] Setup `backend-services/account/domain/validator_test.go`.
  - [ ] Write unit tests using a mock repository:
    - [ ] Assert code format validations (reject letters/symbols, accept numeric).
    - [ ] Assert tenant boundaries (mismatched tenant IDs between parent and child).
    - [ ] Assert mock cycle detection:
      - [ ] A -> B -> C -> A (Detect circular parent loop and fail).
      - [ ] Flat/Valid hierarchy tree path (Assert pass).
- [ ] **Integration Tests (Database Seam)**:
  - [ ] Setup `backend-services/account/db/repository_test.go`.
  - [ ] Configure integration tests executing against a running PostgreSQL instance:
    - [ ] Assert table-level constraints: `UNIQUE(org_id, code)` rolls back duplicate account codes.
    - [ ] Assert `ON DELETE RESTRICT` blocks deletion of a parent account that still has children.
    - [ ] Verify the recursive CTE query successfully detects database cycles.
    - [ ] Verify `SeedDefaultAccounts` creates exactly 13 accounts in a blank database, and handles subsequent calls without data duplication or error.

---

## 4. Definition of Done (DoD)

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **Contracts** | `AccountService` contract is defined and compiles cleanly in Go | `buf lint` passes; `go build ./proto/...` exits 0 |
| **Database Migrations** | Migration script successfully sets up the `accounts` table with foreign keys and unique indexes | Migrations run successfully; checking table structure via pgAdmin/CLI shows correct index and RESTRICT rules |
| **Code Validations** | Account codes are checked for IFRS formats (strictly numeric) | Unit tests in `validator_test.go` cover format constraints |
| **Cycle Detection** | Hierarchical cycles (e.g., A -> B -> C -> A) are blocked | Unit and integration tests verify recursive cycle detection blocks loop creation |
| **Delete Safety** | Accounts with active child accounts cannot be deleted | Integration test verifies delete returns `FailedPrecondition` and DB blocks parent deletion |
| **Seeding Engine** | `SeedDefaultAccounts` installs all 13 standard IFRS accounts atomically and idempotently | Integration test verifies 13 accounts seeded on first run, and subsequent run is safe |
| **Monorepo Build** | Workspace compiles without any package or build resolution conflicts | Root `go build ./...` compiles cleanly with zero errors |

---

## 5. Out of Scope for Week 3

To keep our development cycle focused on tree structure integrity, seeding, and COA validation:
- **Ledger Cross-Service Referencing**: Validating whether an account has active journal entries inside the `ledger-service` database before deletion (this is scheduled for Week 8).
- **Localization**: Support for multilingual account names (e.g., matching regional accounting titles) is out of scope.
- **Hierarchical Balances Calculation**: Tree-wide rollup of account balances (e.g., calculating parent account balances as the sum of child balances) is deferred to Week 4.
