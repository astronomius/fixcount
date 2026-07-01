# Week 5-6 Plan: Invoice Service & Expense Service with Synchronous Ledger Integration

This plan outlines the strategic checklist, database migrations, PostgreSQL Row-Level Security (RLS) policies, core validation checks, cross-service ledger integration rules, testing boundaries, and Definition of Done (DoD) for the **Week 5-6 Milestone** of the **Self-Accounting Microservices** project.

---

## 1. Overview & Strategy

The primary goal of the Week 5-6 milestone is to build two new microservices:
1. **Invoice Service (`invoice-service`)**: Manages the lifecycle of customer invoices (Draft, Issued, Paid, Void) and tracks accounts receivable.
2. **Expense Service (`expense-service`)**: Manages the lifecycle of vendor bills (Draft, Open, Paid, Void) and tracks accounts payable.

Both services must:
- Expose robust gRPC endpoints for CRUD operations and payment recordings.
- Leverage the project's PostgreSQL Row-Level Security (RLS) design to prevent cross-tenant data leaks.
- Integrate synchronously with the `ledger-service` via gRPC to post balanced double-entry journal entries upon critical lifecycle transitions (issuance and payment).

This milestone establishes the transactional accounting lifecycle of the SaaS platform, ensuring that business transactions translate directly and atomically into general ledger records.

---

## 2. Directory & Workspace Layout

To maintain architectural symmetry, the services will be added to the monorepo as follows:

```mermaid
graph TD
    root["/ (Root Monorepo)"] --> proto["/proto (Protobuf Contracts)"]
    root --> backend["/backend-services"]
    root --> gowork["go.work"]

    proto --> invoice_proto["accounting/v1/invoice.proto"]
    proto --> expense_proto["accounting/v1/expense.proto"]

    backend --> invoice["/invoice (New Invoice Service)"]
    backend --> expense["/expense (New Expense Service)"]
    backend --> ledger["/ledger (Ledger Service)"]
    backend --> libs["/libs (Shared Library)"]

    invoice --> invoice_db["invoice/db (Migrations & Repository)"]
    invoice --> invoice_domain["invoice/domain (Validation & State Engine)"]
    invoice --> invoice_server["invoice/server (gRPC Handlers & Ledger Client)"]

    expense --> expense_db["expense/db (Migrations & Repository)"]
    expense --> expense_domain["expense/domain (Validation & State Engine)"]
    expense --> expense_server["expense/server (gRPC Handlers & Ledger Client)"]
```

> [!IMPORTANT]
> The new `invoice` and `expense` services must be registered as modules in the root [go.work](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/go.work) file:
> ```go
> use (
>     ./backend-services/invoice
>     ./backend-services/expense
> )
> ```

---

## 3. Step-by-Step Planning Checklist

### Phase 1: Protobuf Schema & Code Generation

- [ ] **Define Invoice Service Contract**:
  - [ ] Write [proto/accounting/v1/invoice.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/invoice.proto) mapping:
    - [ ] Enums: `InvoiceStatus` (`UNSPECIFIED`, `DRAFT`, `ISSUED`, `PAID`, `VOID`).
    - [ ] Messages: `InvoiceLine` (fields: `id`, `invoice_id`, `description`, `quantity` (double), `unit_price` (`Money`), `amount` (`Money`), `account_id`).
    - [ ] Messages: `Invoice` (fields: `id`, `org_id`, `customer_id`, `amount` (`Money`), `status`, `issue_date` (`Timestamp`), `due_date` (`Timestamp`), `lines` (`repeated InvoiceLine`), `created_at`, `updated_at`).
    - [ ] RPC Methods under `InvoiceService`:
      - [ ] `CreateInvoice`: Initializes draft invoice.
      - [ ] `GetInvoice`: Retrieves single invoice.
      - [ ] `UpdateInvoice`: Modifies draft invoice.
      - [ ] `PayInvoice`: Triggers payment allocation, updates status to `PAID` (if fully settled), and posts Cash/AR ledger legs.
      - [ ] `ListInvoices`: Queries tenant invoices with optional status filters.
- [ ] **Define Expense Service Contract**:
  - [ ] Write [proto/accounting/v1/expense.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/expense.proto) mapping:
    - [ ] Enums: `BillStatus` (`UNSPECIFIED`, `DRAFT`, `OPEN`, `PAID`, `VOID`).
    - [ ] Messages: `BillLine` (fields: `id`, `bill_id`, `description`, `quantity` (double), `unit_price` (`Money`), `amount` (`Money`), `account_id`).
    - [ ] Messages: `Bill` (fields: `id`, `org_id`, `vendor_id`, `amount` (`Money`), `status`, `bill_date` (`Timestamp`), `due_date` (`Timestamp`), `lines` (`repeated BillLine`), `created_at`, `updated_at`).
    - [ ] RPC Methods under `ExpenseService`:
      - [ ] `CreateBill`: Initializes draft vendor bill.
      - [ ] `GetBill`: Retrieves single bill.
      - [ ] `UpdateBill`: Modifies draft bill.
      - [ ] `PayBill`: Triggers payment, updates status to `PAID` (if fully settled), and posts AP/Cash ledger legs.
      - [ ] `ListBills`: Queries tenant bills with optional status filters.
- [ ] **Contract Validation & Generation**:
  - [ ] Run `buf lint` within the `proto/` directory to ensure zero style or syntax violations.
  - [ ] Run `buf format --diff` to verify formatting compliance.
  - [ ] Execute `buf generate` in the `proto/` directory to create Go files for invoices and expenses.

---

### Phase 2: Local PostgreSQL Schema & RLS Setup

- [ ] **Setup `invoice-service` Database Migrations**:
  - [ ] Create a migrations directory at `backend-services/invoice/db/migrations`.
  - [ ] Write schema definition for tables:
    - [ ] `invoices`: `id` (UUID PRIMARY KEY), `org_id` (VARCHAR), `customer_id` (VARCHAR), `status` (VARCHAR), `amount_units` (BIGINT), `amount_currency` (VARCHAR), `amount_scale` (INT), `issue_date` (TIMESTAMPTZ), `due_date` (TIMESTAMPTZ), `created_at` (TIMESTAMPTZ), `updated_at` (TIMESTAMPTZ).
    - [ ] `invoice_lines`: `id` (UUID PRIMARY KEY), `invoice_id` (UUID REFERENCES invoices ON DELETE CASCADE), `description` (TEXT), `quantity` (NUMERIC), `unit_price_units` (BIGINT), `unit_price_currency` (VARCHAR), `unit_price_scale` (INT), `amount_units` (BIGINT), `amount_currency` (VARCHAR), `amount_scale` (INT), `account_id` (VARCHAR), `created_at`, `updated_at`.
    - [ ] Create indices: `idx_invoices_org_id` on `invoices(org_id)` and foreign key indices on `invoice_lines(invoice_id)`.
- [ ] **Setup `expense-service` Database Migrations**:
  - [ ] Create a migrations directory at `backend-services/expense/db/migrations`.
  - [ ] Write schema definition for tables:
    - [ ] `bills`: `id` (UUID PRIMARY KEY), `org_id` (VARCHAR), `vendor_id` (VARCHAR), `status` (VARCHAR), `amount_units` (BIGINT), `amount_currency` (VARCHAR), `amount_scale` (INT), `bill_date` (TIMESTAMPTZ), `due_date` (TIMESTAMPTZ), `created_at` (TIMESTAMPTZ), `updated_at` (TIMESTAMPTZ).
    - [ ] `bill_lines`: `id` (UUID PRIMARY KEY), `bill_id` (UUID REFERENCES bills ON DELETE CASCADE), `description` (TEXT), `quantity` (NUMERIC), `unit_price_units` (BIGINT), `unit_price_currency` (VARCHAR), `unit_price_scale` (INT), `amount_units` (BIGINT), `amount_currency` (VARCHAR), `amount_scale` (INT), `account_id` (VARCHAR), `created_at`, `updated_at`.
    - [ ] Create indices: `idx_bills_org_id` on `bills(org_id)` and foreign key indices on `bill_lines(bill_id)`.
- [ ] **Configure PostgreSQL Row-Level Security (RLS)**:
  - [ ] Enable RLS on all 4 tables: `invoices`, `invoice_lines`, `bills`, and `bill_lines`.
  - [ ] Enforce RLS for owners: Apply `ALTER TABLE ... FORCE ROW LEVEL SECURITY` to prevent bypasses by migration/service connections.
  - [ ] Define RLS policies scoped to `current_setting('app.current_org_id', true)`:
    - [ ] Direct tenant matching for main documents: `org_id = current_setting('app.current_org_id', true)`.
    - [ ] Sub-query RLS policies for lines (e.g. `invoice_id IN (SELECT id FROM invoices WHERE org_id = current_setting('app.current_org_id', true))`) to ensure sub-records inherit the parent record's security boundaries.
- [ ] **Docker Compose & Dev DB Provisioning**:
  - [ ] Define how `invoice-service` and `expense-service` connect to database instances (e.g. separate databases on `self_accounting_postgres` initialized via entrypoint scripts or separate containers).

---

### Phase 3: Domain Validations Layer

- [ ] **Mathematical and Amount Constraints**:
  - [ ] Enforce that line item quantities are strictly positive (`quantity > 0`).
  - [ ] Enforce that line item unit prices are non-negative (`unit_price.amount >= 0`).
  - [ ] Validate amount calculation: for each line, `amount = quantity * unit_price` (adjusting scale differences).
  - [ ] Validate document sum: the invoice/bill's total amount must equal the sum of all line item amounts.
- [ ] **Document Status Transitions**:
  - [ ] Restrict draft edits: Invoices/bills can only be modified (lines, customer/vendor, dates) while in `DRAFT` status. Once issued/opened, they are read-only.
  - [ ] Payment checks: Payments against `ISSUED` invoices and `OPEN` bills must be strictly greater than zero and cannot exceed the remaining unpaid balance.
- [ ] **Temporal Logical Bounds**:
  - [ ] Invoices: `due_date >= issue_date`.
  - [ ] Bills: `due_date >= bill_date`.
  - [ ] Payments: `payment_date >= issue_date` (for invoices) and `payment_date >= bill_date` (for bills).
- [ ] **Customer/Vendor Structural Boundaries**:
  - [ ] Validate that `customer_id` (for invoices) and `vendor_id` (for bills) are non-empty and conform to standard UUID format.
  - [ ] Design a simple validation mock check to simulate customer/vendor existence verification. Return `codes.InvalidArgument` on format failure.

---

### Phase 4: Synchronous Ledger gRPC Integration

- [ ] **gRPC Interceptor and Context Propagation**:
  - [ ] Connect services to [libs/authinterceptor](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/authinterceptor) to automatically intercept tenant context (`org_id`).
  - [ ] Propagate the user's `OrgContext` inside the gRPC client calls to `LedgerService.CreateJournalEntry`.
- [ ] **Double-Entry Posting Logic**:
  - [ ] **Rule 1: Invoice Issuance (DRAFT ➔ ISSUED)**:
    - [ ] **Debit**: `1200` (Accounts Receivable) ➔ Total Invoice Amount
    - [ ] **Credit**: Each `InvoiceLine.account_id` (e.g. `4000` Sales Revenue) ➔ Line Item Amount
    - [ ] **Memo**: `"Invoice Issuance - [Invoice ID] for Customer [Customer ID]"`
  - [ ] **Rule 2: Invoice Payment (ISSUED ➔ PAID)**:
    - [ ] **Debit**: Cash account (default `1000` Cash & Cash Equivalents, or custom `cash_account_id` if specified) ➔ Payment Amount
    - [ ] **Credit**: `1200` (Accounts Receivable) ➔ Payment Amount
    - [ ] **Memo**: `"Invoice Payment - [Invoice ID] for Customer [Customer ID]"`
  - [ ] **Rule 3: Bill Posting (DRAFT ➔ OPEN)**:
    - [ ] **Debit**: Each `BillLine.account_id` (e.g. `5200` Rent Expense or `5000` COGS) ➔ Line Item Amount
    - [ ] **Credit**: `2000` (Accounts Payable) ➔ Total Bill Amount
    - [ ] **Memo**: `"Bill Entry - [Bill ID] from Vendor [Vendor ID]"`
  - [ ] **Rule 4: Bill Payment (OPEN ➔ PAID)**:
    - [ ] **Debit**: `2000` (Accounts Payable) ➔ Payment Amount
    - [ ] **Credit**: Cash account (default `1000` Cash & Cash Equivalents, or custom `cash_account_id` if specified) ➔ Payment Amount
    - [ ] **Memo**: `"Bill Payment - [Bill ID] to Vendor [Vendor ID]"`
- [ ] **Distributed Consistency & Error Boundaries**:
  - [ ] Execute both local database writes (status updates, payments logging) and the gRPC call to `ledger-service` inside a resilient workflow.
  - [ ] If the gRPC call to `ledger-service` fails, the local database state must roll back, ensuring invoice/bill statuses do not mismatch general ledger records.
  - [ ] Implement retry policies with exponential backoff for ledger gRPC failures.

---

### Phase 5: Testing Seams & Verification

- [ ] **Unit Tests (Validation & Logic Seam)**:
  - [ ] Write unit tests for invoice/bill state calculations (`quantity * unit_price`, totals sum, validation errors for negative values).
  - [ ] Test date constraints and remaining payment balances.
- [ ] **Integration Tests (Security RLS Seam)**:
  - [ ] Populate database instances with test data for `Tenant A` and `Tenant B`.
  - [ ] Execute queries with `app.current_org_id` set to `Tenant A` and assert that no `Tenant B` invoices, bills, or line items are read or written.
  - [ ] Verify that empty tenant setting fails or returns zero rows.
- [ ] **Cross-Service Tests (Ledger Client Mock Seam)**:
  - [ ] Implement a Mock `LedgerServiceClient` using standard Go interfaces or `gomock`.
  - [ ] Test that transitioning invoice to `ISSUED` triggers the exact protobuf message schema for `CreateJournalEntry` on the mock client.
  - [ ] Test that calling `PayBill` triggers the correct debit/credit legs.

---

## 4. Definition of Done (DoD)

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **Contracts** | `InvoiceService` and `ExpenseService` schemas compile and are accessible | `buf lint` passes; `go build ./proto/...` compiles without errors |
| **Database Migrations** | Schemas for invoices/bills and line items created with constraints; RLS enabled and forced | Postgres system tables show RLS policies active and `FORCE ROW LEVEL SECURITY` set on all four tables |
| **Domain Validations** | Mathematical checks, temporal dates logical bounds, and customer/vendor UUID format checks are enforced | Unit tests verify invalid inputs are rejected with `codes.InvalidArgument` or `codes.FailedPrecondition` |
| **Ledger Integration** | Status transitions to `ISSUED`/`OPEN` or payments synchronously call `LedgerService` with balanced double-entry legs | Mock tests verify the exact debit/credit account mappings, amounts, and `OrgContext` propagation |
| **Transactional Consistency** | Ledger failures trigger local database rollback | Integration tests verify that if `CreateJournalEntry` fails, the local invoice/bill status remains unmodified |
| **RLS Isolation** | `Tenant A` cannot access, query, or edit `Tenant B` invoices or bills | Integration tests assert strict data boundary isolation at the SQL transaction level |
| **Monorepo Build** | The entire Go monorepo compiles cleanly | `go build ./...` from the workspace root exits with 0 |

---

## 5. Out of Scope

To ensure focus on the core transactional life cycle:
- **Taxation Engines**: Automated calculation of VAT, Sales Tax, or GST is deferred.
- **Foreign Exchange**: Multi-currency conversion and adjustments are deferred; all transactions use a single matching currency.
- **Third-Party Payment Systems**: Direct integrations with payment gateways or bank accounts (e.g. Stripe, Plaid) are out of scope.
