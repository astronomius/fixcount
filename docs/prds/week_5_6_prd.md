# PRD: Week 5-6 — Invoice Service & Expense Service

## Problem Statement

In a multi-tenant SaaS accounting application, recording business transactions through accounts receivable (invoices) and accounts payable (expense bills) is essential. These transactions must seamlessly translate into formal double-entry ledger records. If invoice issuances, invoice payments, bill entries, and bill payments are not automatically and synchronously translated into balanced ledger journal entries, the platform's general ledger becomes desynchronized, leading to inaccurate trial balances and compliance violations. Furthermore, as with all financial records, these records must be strictly isolated per tenant using Row-Level Security (RLS) to prevent cross-tenant data leaks.

## Solution

Build two new microservices: `invoice-service` and `expense-service` to manage the life cycle of customer invoices and vendor bills respectively. 
- Expose gRPC service APIs for CRUD and payment operations.
- Store records in PostgreSQL database tables (`invoices`, `invoice_lines`, `bills`, `bill_lines`) protected by Row-Level Security (RLS) enforced at the database transaction level using session settings.
- Implement synchronous ledger integration: on state changes (issuing/paying invoices, opening/paying bills), call the `ledger-service` client to post balanced double-entry `JournalEntry` transactions, passing the active tenant's context to maintain end-to-end isolation.

## User Stories

1. As a tenant administrator, I want to create a customer invoice in draft status and add line items with specific IFRS account codes, so that I can prepare billing details before finalized issuance.
2. As an accountant, I want to transition a draft invoice to the "Issued" status, so that the system automatically posts the revenue and receivable legs to the general ledger.
3. As a billing coordinator, I want to record payments against an issued invoice, so that the invoice status updates to "Paid" and the cash receipt is debited and accounts receivable credited in the general ledger.
4. As a procurement officer, I want to record a vendor bill with appropriate expense line allocations, so that our accounts payable and expense ledger accounts are accurately updated.
5. As an accountant, I want to record payment of a bill, so that the liability in accounts payable is cleared and cash is reduced in the general ledger.
6. As a security officer, I want to be guaranteed that no user can query or modify another tenant's invoices, invoice lines, bills, or bill lines, enforced via PostgreSQL Row-Level Security.

## Implementation Decisions

### gRPC Contract Extensions

#### Invoice Service Contract (`proto/accounting/v1/invoice.proto`)
Create `invoice.proto` to specify customer billing and payment contracts:

```protobuf
syntax = "proto3";

package accounting.v1;

import "google/protobuf/timestamp.proto";
import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

enum InvoiceStatus {
  INVOICE_STATUS_UNSPECIFIED = 0;
  INVOICE_STATUS_DRAFT = 1;
  INVOICE_STATUS_ISSUED = 2;
  INVOICE_STATUS_PAID = 3;
  INVOICE_STATUS_VOID = 4;
}

message InvoiceLine {
  string id = 1;
  string invoice_id = 2;
  string description = 3;
  double quantity = 4;
  Money unit_price = 5;
  Money amount = 6; // Computed as quantity * unit_price
  string account_id = 7; // Target IFRS revenue account ID/code (e.g., "4000")
}

message Invoice {
  string id = 1;
  string org_id = 2;
  string customer_id = 3;
  Money amount = 4; // Sum of lines amount
  InvoiceStatus status = 5;
  google.protobuf.Timestamp issue_date = 6;
  google.protobuf.Timestamp due_date = 7;
  repeated InvoiceLine lines = 8;
  google.protobuf.Timestamp created_at = 9;
  google.protobuf.Timestamp updated_at = 10;
}

service InvoiceService {
  rpc CreateInvoice (CreateInvoiceRequest) returns (CreateInvoiceResponse);
  rpc GetInvoice (GetInvoiceRequest) returns (GetInvoiceResponse);
  rpc UpdateInvoice (UpdateInvoiceRequest) returns (UpdateInvoiceResponse);
  rpc PayInvoice (PayInvoiceRequest) returns (PayInvoiceResponse);
  rpc ListInvoices (ListInvoicesRequest) returns (ListInvoicesResponse);
}

message CreateInvoiceRequest {
  OrgContext context = 1;
  Invoice invoice = 2;
}

message CreateInvoiceResponse {
  Invoice invoice = 1;
}

message GetInvoiceRequest {
  OrgContext context = 1;
  string id = 2;
}

message GetInvoiceResponse {
  Invoice invoice = 1;
}

message UpdateInvoiceRequest {
  OrgContext context = 1;
  Invoice invoice = 2;
}

message UpdateInvoiceResponse {
  Invoice invoice = 1;
}

message PayInvoiceRequest {
  OrgContext context = 1;
  string id = 2;
  Money payment_amount = 3;
  google.protobuf.Timestamp payment_date = 4;
  string cash_account_id = 5; // Optional custom cash account (defaults to "1000")
}

message PayInvoiceResponse {
  Invoice invoice = 1;
  string journal_entry_id = 2;
}

message ListInvoicesRequest {
  OrgContext context = 1;
  InvoiceStatus status_filter = 2;
}

message ListInvoicesResponse {
  repeated Invoice invoices = 1;
}
```

#### Expense Service Contract (`proto/accounting/v1/expense.proto`)
Create `expense.proto` to specify vendor billing and payment contracts:

```protobuf
syntax = "proto3";

package accounting.v1;

import "google/protobuf/timestamp.proto";
import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

enum BillStatus {
  BILL_STATUS_UNSPECIFIED = 0;
  BILL_STATUS_DRAFT = 1;
  BILL_STATUS_OPEN = 2;
  BILL_STATUS_PAID = 3;
  BILL_STATUS_VOID = 4;
}

message BillLine {
  string id = 1;
  string bill_id = 2;
  string description = 3;
  double quantity = 4;
  Money unit_price = 5;
  Money amount = 6; // Computed as quantity * unit_price
  string account_id = 7; // Target IFRS expense/asset account ID/code (e.g., "5200")
}

message Bill {
  string id = 1;
  string org_id = 2;
  string vendor_id = 3;
  Money amount = 4; // Sum of lines amount
  BillStatus status = 5;
  google.protobuf.Timestamp bill_date = 6;
  google.protobuf.Timestamp due_date = 7;
  repeated BillLine lines = 8;
  google.protobuf.Timestamp created_at = 9;
  google.protobuf.Timestamp updated_at = 10;
}

service ExpenseService {
  rpc CreateBill (CreateBillRequest) returns (CreateBillResponse);
  rpc GetBill (GetBillRequest) returns (GetBillResponse);
  rpc UpdateBill (UpdateBillRequest) returns (UpdateBillResponse);
  rpc PayBill (PayBillRequest) returns (PayBillResponse);
  rpc ListBills (ListBillsRequest) returns (ListBillsResponse);
}

message CreateBillRequest {
  OrgContext context = 1;
  Bill bill = 2;
}

message CreateBillResponse {
  Bill bill = 1;
}

message GetBillRequest {
  OrgContext context = 1;
  string id = 2;
}

message GetBillResponse {
  Bill bill = 1;
}

message UpdateBillRequest {
  OrgContext context = 1;
  Bill bill = 2;
}

message UpdateBillResponse {
  Bill bill = 1;
}

message PayBillRequest {
  OrgContext context = 1;
  string id = 2;
  Money payment_amount = 3;
  google.protobuf.Timestamp payment_date = 4;
  string cash_account_id = 5; // Optional custom cash account (defaults to "1000")
}

message PayBillResponse {
  Bill bill = 1;
  string journal_entry_id = 2;
}

message ListBillsRequest {
  OrgContext context = 1;
  BillStatus status_filter = 2;
}

message ListBillsResponse {
  repeated Bill bills = 1;
}
```

### Database Tables Schema

Database tables will reside in service-specific PostgreSQL databases. 

#### Invoices & InvoiceLines Tables (`invoice-service`)
```sql
CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id VARCHAR(255) NOT NULL,
    customer_id VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    issue_date TIMESTAMPTZ NOT NULL,
    due_date TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_invoices_org_id ON invoices(org_id);

CREATE TABLE invoice_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    description TEXT NOT NULL,
    quantity NUMERIC(12, 4) NOT NULL,
    unit_price_units BIGINT NOT NULL,
    unit_price_currency VARCHAR(3) NOT NULL,
    unit_price_scale INT NOT NULL DEFAULT 2,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    account_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

#### Bills & BillLines Tables (`expense-service`)
```sql
CREATE TABLE bills (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id VARCHAR(255) NOT NULL,
    vendor_id VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    bill_date TIMESTAMPTZ NOT NULL,
    due_date TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_bills_org_id ON bills(org_id);

CREATE TABLE bill_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bill_id UUID NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
    description TEXT NOT NULL,
    quantity NUMERIC(12, 4) NOT NULL,
    unit_price_units BIGINT NOT NULL,
    unit_price_currency VARCHAR(3) NOT NULL,
    unit_price_scale INT NOT NULL DEFAULT 2,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    account_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### PostgreSQL Row-Level Security (RLS) Policies

All tables must have PostgreSQL Row-Level Security enabled. In accordance with the project's security architecture, queries are wrapped in transactions using the shared `TransactionManager.ExecuteInTx` callback, which executes `SELECT set_config('app.current_org_id', $1, true)` immediately upon opening a connection. This session variable `app.current_org_id` is evaluated in the RLS policies.

```sql
-- Enable RLS
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE bills ENABLE ROW LEVEL SECURITY;
ALTER TABLE bill_lines ENABLE ROW LEVEL SECURITY;

-- Invoices & InvoiceLines RLS Policies
CREATE POLICY tenant_invoices_policy ON invoices
    USING (org_id = current_setting('app.current_org_id', true));

CREATE POLICY tenant_invoice_lines_policy ON invoice_lines
    USING (invoice_id IN (
        SELECT id FROM invoices WHERE org_id = current_setting('app.current_org_id', true)
    ));

-- Bills & BillLines RLS Policies
CREATE POLICY tenant_bills_policy ON bills
    USING (org_id = current_setting('app.current_org_id', true));

CREATE POLICY tenant_bill_lines_policy ON bill_lines
    USING (bill_id IN (
        SELECT id FROM bills WHERE org_id = current_setting('app.current_org_id', true)
    ));
```

### Ledger Integration & Double-Entry Logic

When an Invoice or Bill transitions into a status that represents a financial event (issuance or payment), the service MUST synchronously make a gRPC call to `LedgerService.CreateJournalEntry`. 

#### Context Propagation & Isolation
To maintain strict tenant isolation during the cross-service call, the originating service (`invoice-service` or `expense-service`) must propagate the `OrgContext` (containing the tenant's `org_id`) inside the `CreateJournalEntryRequest`. The `ledger-service` interceptor will validate this context, and its `TransactionManager` will enforce RLS on the ledger tables.

#### Double-Entry Ledger Posting Rules

##### 1. Invoice Issuance (DRAFT ➔ ISSUED)
Occurs when an invoice status transitions to `ISSUED`.
- **Journal Entry Details**:
  - `memo`: `"Invoice Issuance - [Invoice ID] for Customer [Customer ID]"`
  - `date`: Invoice `issue_date`
- **Balanced Legs**:
  - **Debit**: `1200` (Accounts Receivable) ➔ Total Invoice Amount
  - **Credit**: For each `InvoiceLine`, write a credit leg with its `account_id` (typically `4000` Sales Revenue) and line `amount`.

##### 2. Invoice Payment (ISSUED ➔ PAID)
Occurs when `PayInvoice` is called and payment succeeds. Partial payments are tracked; the invoice status transitions to `PAID` once the outstanding balance is zero.
- **Journal Entry Details**:
  - `memo`: `"Invoice Payment - [Invoice ID] for Customer [Customer ID]"`
  - `date`: Payment Date
- **Balanced Legs**:
  - **Debit**: Custom cash account (default `1000` Cash & Cash Equivalents) ➔ Payment Amount
  - **Credit**: `1200` (Accounts Receivable) ➔ Payment Amount

##### 3. Bill Posting (DRAFT ➔ OPEN)
Occurs when a bill status transitions to `OPEN`.
- **Journal Entry Details**:
  - `memo`: `"Bill Entry - [Bill ID] from Vendor [Vendor ID]"`
  - `date`: Bill `bill_date`
- **Balanced Legs**:
  - **Debit**: For each `BillLine`, write a debit leg with its `account_id` (e.g., `5200` Rent Expense or `5000` COGS) and line `amount`.
  - **Credit**: `2000` (Accounts Payable) ➔ Total Bill Amount

##### 4. Bill Payment (OPEN ➔ PAID)
Occurs when `PayBill` is called and payment succeeds. Partial payments are tracked; the bill status transitions to `PAID` once the outstanding balance is zero.
- **Journal Entry Details**:
  - `memo`: `"Bill Payment - [Bill ID] to Vendor [Vendor ID]"`
  - `date`: Payment Date
- **Balanced Legs**:
  - **Debit**: `2000` (Accounts Payable) ➔ Payment Amount
  - **Credit**: Custom cash account (default `1000` Cash & Cash Equivalents) ➔ Payment Amount

### Validation Checks

#### 1. Mathematical and Amount Checks
- **Non-Negative Quantities**: Line item quantities must be strictly positive (`quantity > 0`).
- **Non-Negative Unit Prices**: Line item unit prices must be non-negative (`unit_price.amount >= 0`).
- **Correct Line Amounts**: For each line item, the computed line `amount` must equal `quantity * unit_price` (taking scale variations into account).
- **Correct Total Amount**: The invoice/bill total `amount` must equal the sum of all line item amounts, and must be non-negative.
- **Payment Verification**: Payment amounts in `PayInvoice` and `PayBill` requests must be strictly greater than zero and cannot exceed the remaining unpaid balance of the invoice/bill.

#### 2. Date Constraints
- **Invoices**: `due_date` must be greater than or equal to `issue_date`.
- **Bills**: `due_date` must be greater than or equal to `bill_date`.
- **Payments**: The payment date must be greater than or equal to the document date (`payment_date >= issue_date` or `payment_date >= bill_date`).

#### 3. Customer & Vendor Existence Mock Boundaries
Since customers and vendors are external entities that do not reside within the core accounting services:
- The system must validate that the `customer_id` (for invoices) and `vendor_id` (for bills) conform to a valid UUID format.
- The service validation layer must verify existence against a mock repository or simple validator boundary (e.g., mock check that returns success for non-empty UUIDs). Any empty or invalid UUID format must result in a `codes.InvalidArgument` gRPC status error.

## Testing Decisions

### Seam Testing Approach

1. **Unit Tests (Logic Seam)**:
   - Validate mathematical formulas for line item calculations: verify total calculation matches the sum of lines, and that unit price and quantities reject negative values.
   - Validate date logical bounds: verify that requests with due dates before issue/bill dates return appropriate validation errors.
   - Validate cash account selection and remaining balance calculations.
2. **Integration Tests (Security RLS Seam)**:
   - Configure integration test databases with RLS enabled on `invoices` and `bills`.
   - Seed invoices/bills for two separate organization IDs (`Tenant A` and `Tenant B`).
   - Execute queries with `app.current_org_id` set to `Tenant A` and verify that no `Tenant B` invoices or bills are accessible or mutable.
3. **Cross-Service Integration (Ledger Posting Seam)**:
   - Write tests that mock the `LedgerService` client.
   - Verify that transitioning an invoice to `ISSUED` or paying a bill triggers a `CreateJournalEntry` gRPC request with the correct account mappings, amounts, and `OrgContext`.

## Out of Scope

- Automated calculation of transaction taxes (e.g. Sales Tax, VAT, GST).
- Managing currency conversions or foreign exchange adjustments (all lines and documents must use a single, uniform currency).
- Direct integrations with third-party invoicing portals or vendor payment networks.
