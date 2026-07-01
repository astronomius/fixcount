# Architectural Blueprint: Week 5-6 — Invoice Service & Expense Service with Synchronous Ledger Integration

This blueprint defines the technical specification for the Week 5-6 milestone of the **Self-Accounting Microservices** project. It specifies the monorepo directory tree, Protobuf schemas, PostgreSQL DDL migrations, Row-Level Security (RLS) policies, and Go interfaces/types for repositories, domain validators, and cross-service ledger integration layers under the **Option B** directory layout.

---

## 1. Project Directory Layout (Option B Extensions)

This directory map extends the Option B workspace layout to include all files created or modified during the Week 5-6 implementation phase.

```text
. (Workspace Root)
├── go.work                                             # Go workspace (UPDATED: includes ./backend-services/invoice and ./backend-services/expense)
├── proto/                                              # Protocol Buffer definitions and CLI configs
│   ├── buf.yaml
│   ├── buf.gen.yaml
│   └── accounting/
│       └── v1/
│           ├── core.proto                              # Shared schemas (OrgContext, Money, etc.)
│           ├── ledger.proto                            # LedgerService contract definition
│           ├── account.proto                           # AccountService contract definition
│           ├── auth.proto                              # AuthService contract definition
│           ├── invoice.proto                           # NEW: InvoiceService contract definition
│           └── expense.proto                           # NEW: ExpenseService contract definition
├── backend-services/                                   # Go microservices root directory
│   ├── libs/                                           # Shared backend libraries and utilities
│   │   └── authinterceptor/                            # Shared auth interceptor package
│   │       ├── interceptor.go
│   │       └── tx_manager.go                           # PostgreSQL transaction session binding (SET LOCAL app.current_org_id)
│   ├── invoice/                                        # NEW: Invoice microservice
│   │   ├── go.mod                                      # Module descriptor and replaces
│   │   ├── main.go                                     # Server entrypoint
│   │   ├── db/                                         # Data persistence layer
│   │   │   ├── repository.go                           # PostgreSQL invoice repository
│   │   │   └── migrations/                             # Schema migration SQL files
│   │   │       ├── 000001_create_invoice_schema.up.sql   # DDL UP: tables, indexes, RLS setup
│   │   │       └── 000001_create_invoice_schema.down.sql # DDL DOWN: teardown migrations
│   │   ├── domain/                                     # Domain validation and logic
│   │   │   └── validator.go                            # Mathematically and temporal bounds validations
│   │   └── server/                                     # gRPC handlers and clients
│   │       ├── handler.go                              # Handles Create/Get/Update/Pay/List gRPC requests
│   │       └── ledger_client.go                        # gRPC client wrapper to post Journal Entries
│   └── expense/                                        # NEW: Expense microservice
│       ├── go.mod                                      # Module descriptor and replaces
│       ├── main.go                                     # Server entrypoint
│       ├── db/                                         # Data persistence layer
│       │   ├── repository.go                           # PostgreSQL bill repository
│       │   └── migrations/                             # Schema migration SQL files
│       │       ├── 000001_create_expense_schema.up.sql   # DDL UP: tables, indexes, RLS setup
│       │       └── 000001_create_expense_schema.down.sql # DDL DOWN: teardown migrations
│       ├── domain/                                     # Domain validation and logic
│       │   └── validator.go                            # Mathematically and temporal bounds validations
│       └── server/                                     # gRPC handlers and clients
│           ├── handler.go                              # Handles Create/Get/Update/Pay/List gRPC requests
│           └── ledger_client.go                        # gRPC client wrapper to post Journal Entries
└── docs/
    └── blueprints/
        └── week_5_6_blueprint.md                       # This file
```

---

## 2. Protobuf Schema Contracts

### 2.1 Invoice Service Contract (`proto/accounting/v1/invoice.proto`)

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

### 2.2 Expense Service Contract (`proto/accounting/v1/expense.proto`)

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

---

## 3. SQL Migration Scripts (DDL Schema)

### 3.1 Invoice Service Migrations
`backend-services/invoice/db/migrations/000001_create_invoice_schema.up.sql`:

```sql
-- Up Migration: 000001_create_invoice_schema.up.sql

CREATE TABLE IF NOT EXISTS invoices (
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

CREATE INDEX IF NOT EXISTS idx_invoices_org_id ON invoices(org_id);
CREATE INDEX IF NOT EXISTS idx_invoices_status ON invoices(status);

CREATE TABLE IF NOT EXISTS invoice_lines (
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

CREATE INDEX IF NOT EXISTS idx_invoice_lines_invoice_id ON invoice_lines(invoice_id);

-- Track partial payments locally
CREATE TABLE IF NOT EXISTS invoice_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    payment_date TIMESTAMPTZ NOT NULL,
    journal_entry_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_invoice_payments_invoice_id ON invoice_payments(invoice_id);

-- Enable and Force RLS
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoices FORCE ROW LEVEL SECURITY;

ALTER TABLE invoice_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_lines FORCE ROW LEVEL SECURITY;

ALTER TABLE invoice_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_payments FORCE ROW LEVEL SECURITY;

-- Tenant Isolation Policies
CREATE POLICY tenant_invoices_policy ON invoices
    FOR ALL
    USING (org_id = current_setting('app.current_org_id', true))
    WITH CHECK (org_id = current_setting('app.current_org_id', true));

CREATE POLICY tenant_invoice_lines_policy ON invoice_lines
    FOR ALL
    USING (EXISTS (
        SELECT 1 FROM invoices 
        WHERE invoices.id = invoice_lines.invoice_id
          AND invoices.org_id = current_setting('app.current_org_id', true)
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM invoices 
        WHERE invoices.id = invoice_lines.invoice_id
          AND invoices.org_id = current_setting('app.current_org_id', true)
    ));

CREATE POLICY tenant_invoice_payments_policy ON invoice_payments
    FOR ALL
    USING (EXISTS (
        SELECT 1 FROM invoices 
        WHERE invoices.id = invoice_payments.invoice_id
          AND invoices.org_id = current_setting('app.current_org_id', true)
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM invoices 
        WHERE invoices.id = invoice_payments.invoice_id
          AND invoices.org_id = current_setting('app.current_org_id', true)
    ));
```

`backend-services/invoice/db/migrations/000001_create_invoice_schema.down.sql`:

```sql
-- Down Migration: 000001_create_invoice_schema.down.sql

DROP POLICY IF EXISTS tenant_invoice_payments_policy ON invoice_payments;
DROP POLICY IF EXISTS tenant_invoice_lines_policy ON invoice_lines;
DROP POLICY IF EXISTS tenant_invoices_policy ON invoices;

ALTER TABLE invoice_payments DISABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_lines DISABLE ROW LEVEL SECURITY;
ALTER TABLE invoices DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS invoice_payments;
DROP TABLE IF EXISTS invoice_lines;
DROP TABLE IF EXISTS invoices;
```

---

### 3.2 Expense Service Migrations
`backend-services/expense/db/migrations/000001_create_expense_schema.up.sql`:

```sql
-- Up Migration: 000001_create_expense_schema.up.sql

CREATE TABLE IF NOT EXISTS bills (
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

CREATE INDEX IF NOT EXISTS idx_bills_org_id ON bills(org_id);
CREATE INDEX IF NOT EXISTS idx_bills_status ON bills(status);

CREATE TABLE IF NOT EXISTS bill_lines (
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

CREATE INDEX IF NOT EXISTS idx_bill_lines_bill_id ON bill_lines(bill_id);

-- Track partial payments locally
CREATE TABLE IF NOT EXISTS bill_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bill_id UUID NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    payment_date TIMESTAMPTZ NOT NULL,
    journal_entry_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_bill_payments_bill_id ON bill_payments(bill_id);

-- Enable and Force RLS
ALTER TABLE bills ENABLE ROW LEVEL SECURITY;
ALTER TABLE bills FORCE ROW LEVEL SECURITY;

ALTER TABLE bill_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE bill_lines FORCE ROW LEVEL SECURITY;

ALTER TABLE bill_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE bill_payments FORCE ROW LEVEL SECURITY;

-- Tenant Isolation Policies
CREATE POLICY tenant_bills_policy ON bills
    FOR ALL
    USING (org_id = current_setting('app.current_org_id', true))
    WITH CHECK (org_id = current_setting('app.current_org_id', true));

CREATE POLICY tenant_bill_lines_policy ON bill_lines
    FOR ALL
    USING (EXISTS (
        SELECT 1 FROM bills 
        WHERE bills.id = bill_lines.bill_id
          AND bills.org_id = current_setting('app.current_org_id', true)
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM bills 
        WHERE bills.id = bill_lines.bill_id
          AND bills.org_id = current_setting('app.current_org_id', true)
    ));

CREATE POLICY tenant_bill_payments_policy ON bill_payments
    FOR ALL
    USING (EXISTS (
        SELECT 1 FROM bills 
        WHERE bills.id = bill_payments.bill_id
          AND bills.org_id = current_setting('app.current_org_id', true)
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM bills 
        WHERE bills.id = bill_payments.bill_id
          AND bills.org_id = current_setting('app.current_org_id', true)
    ));
```

`backend-services/expense/db/migrations/000001_create_expense_schema.down.sql`:

```sql
-- Down Migration: 000001_create_expense_schema.down.sql

DROP POLICY IF EXISTS tenant_bill_payments_policy ON bill_payments;
DROP POLICY IF EXISTS tenant_bill_lines_policy ON bill_lines;
DROP POLICY IF EXISTS tenant_bills_policy ON bills;

ALTER TABLE bill_payments DISABLE ROW LEVEL SECURITY;
ALTER TABLE bill_lines DISABLE ROW LEVEL SECURITY;
ALTER TABLE bills DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS bill_payments;
DROP TABLE IF EXISTS bill_lines;
DROP TABLE IF EXISTS bills;
```

---

## 4. Go Structural Specifications

### 4.1 Invoices Repository: `backend-services/invoice/db/repository.go`

This layer defines persistence adapters mapped under RLS transaction execution blocks.

```go
package db

import (
	"context"
	"database/sql"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// Persistence structs
type InvoiceRow struct {
	ID             string    `db:"id"`
	OrgID          string    `db:"org_id"`
	CustomerID     string    `db:"customer_id"`
	Status         string    `db:"status"`
	AmountUnits    int64     `db:"amount_units"`
	AmountCurrency string    `db:"amount_currency"`
	AmountScale    int32     `db:"amount_scale"`
	IssueDate      time.Time `db:"issue_date"`
	DueDate        time.Time `db:"due_date"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

type InvoiceLineRow struct {
	ID                string  `db:"id"`
	InvoiceID         string  `db:"invoice_id"`
	Description       string  `db:"description"`
	Quantity          float64 `db:"quantity"`
	UnitPriceUnits    int64   `db:"unit_price_units"`
	UnitPriceCurrency string  `db:"unit_price_currency"`
	UnitPriceScale    int32   `db:"unit_price_scale"`
	AmountUnits       int64   `db:"amount_units"`
	AmountCurrency    string  `db:"amount_currency"`
	AmountScale       int32   `db:"amount_scale"`
	AccountID         string  `db:"account_id"`
}

type InvoicePaymentRow struct {
	ID             string    `db:"id"`
	InvoiceID      string    `db:"invoice_id"`
	AmountUnits    int64     `db:"amount_units"`
	AmountCurrency string    `db:"amount_currency"`
	AmountScale    int32     `db:"amount_scale"`
	PaymentDate    time.Time `db:"payment_date"`
	JournalEntryID string    `db:"journal_entry_id"`
	CreatedAt      time.Time `db:"created_at"`
}

// InvoiceRepository encapsulates storage rules
type InvoiceRepository interface {
	CreateInvoice(ctx context.Context, invoice *pb.Invoice) (*pb.Invoice, error)
	GetInvoice(ctx context.Context, id string) (*pb.Invoice, error)
	UpdateInvoice(ctx context.Context, invoice *pb.Invoice) (*pb.Invoice, error)
	UpdateInvoiceStatus(ctx context.Context, id string, status pb.InvoiceStatus) error
	ListInvoices(ctx context.Context, status pb.InvoiceStatus) ([]*pb.Invoice, error)
	RecordPayment(ctx context.Context, invoiceID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Invoice, error)
	GetUnpaidBalance(ctx context.Context, invoiceID string) (*pb.Money, error)
}
```

---

### 4.2 Invoice Domain Validator: `backend-services/invoice/domain/validator.go`

Domain model checks enforce strictly positive amounts, logical constraints on invoice dates, and formatted UUIDs.

```go
package domain

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// DocumentValidator validates business model logic rules
type DocumentValidator interface {
	ValidateInvoice(ctx context.Context, invoice *pb.Invoice) error
	ValidateInvoicePayment(ctx context.Context, invoice *pb.Invoice, paymentAmount *pb.Money, unpaidBalance *pb.Money) error
}

type InvoiceValidator struct{}

func NewInvoiceValidator() DocumentValidator {
	return &InvoiceValidator{}
}

func (v *InvoiceValidator) ValidateInvoice(ctx context.Context, inv *pb.Invoice) error {
	if inv == nil {
		return errors.New("invoice is nil")
	}

	// UUID Formatting bounds
	if _, err := uuid.Parse(inv.CustomerId); err != nil {
		return fmt.Errorf("invalid customer ID format: %w", err)
	}

	if len(inv.Lines) == 0 {
		return errors.New("invoice must have at least one line item")
	}

	// Temporal chronological logic
	if inv.IssueDate == nil || inv.DueDate == nil {
		return errors.New("invoice issue date and due date are required")
	}
	if inv.DueDate.AsTime().Before(inv.IssueDate.AsTime()) {
		return errors.New("invoice due date cannot be before issue date")
	}

	var computedTotal int64
	currency := inv.Amount.Currency
	scale := inv.Amount.Scale

	for _, line := range inv.Lines {
		if line.Quantity <= 0 {
			return fmt.Errorf("line item quantity must be greater than zero, got: %f", line.Quantity)
		}
		if line.UnitPrice == nil || line.UnitPrice.Amount < 0 {
			return errors.New("line item unit price must be non-negative")
		}
		if line.UnitPrice.Currency != currency || line.Amount.Currency != currency {
			return errors.New("currency mismatch between invoice headers and line items")
		}
		if line.UnitPrice.Scale != scale || line.Amount.Scale != scale {
			return errors.New("scale mismatch between invoice headers and line items")
		}

		// Quantity * UnitPrice math check
		expectedLineAmount := int64(line.Quantity * float64(line.UnitPrice.Amount))
		if expectedLineAmount != line.Amount.Amount {
			return fmt.Errorf("line amount mathematical mismatch: expected %d, got %d", expectedLineAmount, line.Amount.Amount)
		}

		computedTotal += line.Amount.Amount
	}

	if computedTotal != inv.Amount.Amount {
		return fmt.Errorf("invoice total amount mismatch: expected %d, got %d", computedTotal, inv.Amount.Amount)
	}

	return nil
}

func (v *InvoiceValidator) ValidateInvoicePayment(ctx context.Context, inv *pb.Invoice, paymentAmount *pb.Money, unpaidBalance *pb.Money) error {
	if paymentAmount == nil || paymentAmount.Amount <= 0 {
		return errors.New("payment amount must be greater than zero")
	}
	if paymentAmount.Currency != inv.Amount.Currency {
		return fmt.Errorf("payment currency %s does not match invoice currency %s", paymentAmount.Currency, inv.Amount.Currency)
	}
	if paymentAmount.Amount > unpaidBalance.Amount {
		return fmt.Errorf("payment amount %d exceeds unpaid balance %d", paymentAmount.Amount, unpaidBalance.Amount)
	}
	return nil
}
```

---

### 4.3 Expenses Repository: `backend-services/expense/db/repository.go`

```go
package db

import (
	"context"
	"database/sql"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// Persistence structs
type BillRow struct {
	ID             string    `db:"id"`
	OrgID          string    `db:"org_id"`
	VendorID       string    `db:"vendor_id"`
	Status         string    `db:"status"`
	AmountUnits    int64     `db:"amount_units"`
	AmountCurrency string    `db:"amount_currency"`
	AmountScale    int32     `db:"amount_scale"`
	BillDate       time.Time `db:"bill_date"`
	DueDate        time.Time `db:"due_date"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

type BillLineRow struct {
	ID                string  `db:"id"`
	BillID            string  `db:"bill_id"`
	Description       string  `db:"description"`
	Quantity          float64 `db:"quantity"`
	UnitPriceUnits    int64   `db:"unit_price_units"`
	UnitPriceCurrency string  `db:"unit_price_currency"`
	UnitPriceScale    int32   `db:"unit_price_scale"`
	AmountUnits       int64   `db:"amount_units"`
	AmountCurrency    string  `db:"amount_currency"`
	AmountScale       int32   `db:"amount_scale"`
	AccountID         string  `db:"account_id"`
}

type BillPaymentRow struct {
	ID             string    `db:"id"`
	BillID         string    `db:"bill_id"`
	AmountUnits    int64     `db:"amount_units"`
	AmountCurrency string    `db:"amount_currency"`
	AmountScale    int32     `db:"amount_scale"`
	PaymentDate    time.Time `db:"payment_date"`
	JournalEntryID string    `db:"journal_entry_id"`
	CreatedAt      time.Time `db:"created_at"`
}

// BillRepository encapsulates storage rules
type BillRepository interface {
	CreateBill(ctx context.Context, bill *pb.Bill) (*pb.Bill, error)
	GetBill(ctx context.Context, id string) (*pb.Bill, error)
	UpdateBill(ctx context.Context, bill *pb.Bill) (*pb.Bill, error)
	UpdateBillStatus(ctx context.Context, id string, status pb.BillStatus) error
	ListBills(ctx context.Context, status pb.BillStatus) ([]*pb.Bill, error)
	RecordPayment(ctx context.Context, billID string, paymentAmount *pb.Money, paymentDate time.Time, journalEntryID string) (*pb.Bill, error)
	GetUnpaidBalance(ctx context.Context, billID string) (*pb.Money, error)
}
```

---

### 4.4 Expense Domain Validator: `backend-services/expense/domain/validator.go`

```go
package domain

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// DocumentValidator validates business model logic rules
type DocumentValidator interface {
	ValidateBill(ctx context.Context, bill *pb.Bill) error
	ValidateBillPayment(ctx context.Context, bill *pb.Bill, paymentAmount *pb.Money, unpaidBalance *pb.Money) error
}

type BillValidator struct{}

func NewBillValidator() DocumentValidator {
	return &BillValidator{}
}

func (v *BillValidator) ValidateBill(ctx context.Context, bill *pb.Bill) error {
	if bill == nil {
		return errors.New("bill is nil")
	}

	// UUID Formatting bounds
	if _, err := uuid.Parse(bill.VendorId); err != nil {
		return fmt.Errorf("invalid vendor ID format: %w", err)
	}

	if len(bill.Lines) == 0 {
		return errors.New("bill must have at least one line item")
	}

	// Temporal chronological logic
	if bill.BillDate == nil || bill.DueDate == nil {
		return errors.New("bill date and due date are required")
	}
	if bill.DueDate.AsTime().Before(bill.BillDate.AsTime()) {
		return errors.New("bill due date cannot be before bill date")
	}

	var computedTotal int64
	currency := bill.Amount.Currency
	scale := bill.Amount.Scale

	for _, line := range bill.Lines {
		if line.Quantity <= 0 {
			return fmt.Errorf("line item quantity must be greater than zero, got: %f", line.Quantity)
		}
		if line.UnitPrice == nil || line.UnitPrice.Amount < 0 {
			return errors.New("line item unit price must be non-negative")
		}
		if line.UnitPrice.Currency != currency || line.Amount.Currency != currency {
			return errors.New("currency mismatch between bill headers and line items")
		}
		if line.UnitPrice.Scale != scale || line.Amount.Scale != scale {
			return errors.New("scale mismatch between bill headers and line items")
		}

		// Quantity * UnitPrice math check
		expectedLineAmount := int64(line.Quantity * float64(line.UnitPrice.Amount))
		if expectedLineAmount != line.Amount.Amount {
			return fmt.Errorf("line amount mathematical mismatch: expected %d, got %d", expectedLineAmount, line.Amount.Amount)
		}

		computedTotal += line.Amount.Amount
	}

	if computedTotal != bill.Amount.Amount {
		return fmt.Errorf("bill total amount mismatch: expected %d, got %d", computedTotal, bill.Amount.Amount)
	}

	return nil
}

func (v *BillValidator) ValidateBillPayment(ctx context.Context, bill *pb.Bill, paymentAmount *pb.Money, unpaidBalance *pb.Money) error {
	if paymentAmount == nil || paymentAmount.Amount <= 0 {
		return errors.New("payment amount must be greater than zero")
	}
	if paymentAmount.Currency != bill.Amount.Currency {
		return fmt.Errorf("payment currency %s does not match bill currency %s", paymentAmount.Currency, bill.Amount.Currency)
	}
	if paymentAmount.Amount > unpaidBalance.Amount {
		return fmt.Errorf("payment amount %d exceeds unpaid balance %d", paymentAmount.Amount, unpaidBalance.Amount)
	}
	return nil
}
```

---

### 4.5 Cross-Service Ledger Integration Layers

#### Ledger Integration Interface (`backend-services/invoice/server/ledger_client.go` & `backend-services/expense/server/ledger_client.go`)

This interface exposes actions translating local state updates into formal balanced double-entry posts.

```go
package server

import (
	"context"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// LedgerPoster abstracts client-side interactions to CreateJournalEntry
type LedgerPoster interface {
	PostInvoiceIssuance(ctx context.Context, invoice *pb.Invoice) (string, error)
	PostInvoicePayment(ctx context.Context, invoice *pb.Invoice, paymentAmount *pb.Money, paymentDate time.Time, cashAccountID string) (string, error)
	PostBillPosting(ctx context.Context, bill *pb.Bill) (string, error)
	PostBillPayment(ctx context.Context, bill *pb.Bill, paymentAmount *pb.Money, paymentDate time.Time, cashAccountID string) (string, error)
}
```

#### Reference implementation of LedgerPoster:

```go
package server

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type GrpcLedgerPoster struct {
	ledgerClient pb.LedgerServiceClient
}

func NewGrpcLedgerPoster(client pb.LedgerServiceClient) LedgerPoster {
	return &GrpcLedgerPoster{ledgerClient: client}
}

// Helper to extract OrgContext from Go Context and inject it into request
func extractOrgContext(ctx context.Context) (*pb.OrgContext, error) {
	orgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || orgID == "" {
		return nil, fmt.Errorf("missing tenant context in calling thread")
	}
	userID, _ := authinterceptor.UserIDFromContext(ctx)
	role, _ := authinterceptor.RoleFromContext(ctx)
	return &pb.OrgContext{
		OrgId:  orgID,
		UserId: userID,
		Role:   role,
	}, nil
}

func (p *GrpcLedgerPoster) PostInvoiceIssuance(ctx context.Context, invoice *pb.Invoice) (string, error) {
	orgCtx, err := extractOrgContext(ctx)
	if err != nil {
		return "", err
	}

	entryID := uuid.New().String()
	
	// Rule 1: Invoice Issuance (DRAFT -> ISSUED)
	// DEBIT: 1200 (Accounts Receivable) -> Total Invoice Amount
	// CREDIT: Each Line's account_id (e.g. 4000) -> Line Amount
	lines := make([]*pb.EntryLine, 0, len(invoice.Lines)+1)
	
	// Debit Leg
	lines = append(lines, &pb.EntryLine{
		AccountId: "1200",
		Debit:     invoice.Amount,
	})

	// Credit Legs
	for _, line := range invoice.Lines {
		lines = append(lines, &pb.EntryLine{
			AccountId: line.AccountId,
			Credit:    line.Amount,
		})
	}

	req := &pb.CreateJournalEntryRequest{
		Context: orgCtx,
		Entry: &pb.JournalEntry{
			Id:     entryID,
			OrgId:  invoice.OrgId,
			Date:   invoice.IssueDate,
			Memo:   fmt.Sprintf("Invoice Issuance - %s for Customer %s", invoice.Id, invoice.CustomerId),
			Lines:  lines,
		},
	}

	_, err = p.ledgerClient.CreateJournalEntry(ctx, req)
	if err != nil {
		return "", fmt.Errorf("ledger integration failed: %w", err)
	}

	return entryID, nil
}

func (p *GrpcLedgerPoster) PostInvoicePayment(ctx context.Context, invoice *pb.Invoice, paymentAmount *pb.Money, paymentDate time.Time, cashAccountID string) (string, error) {
	orgCtx, err := extractOrgContext(ctx)
	if err != nil {
		return "", err
	}

	entryID := uuid.New().String()
	if cashAccountID == "" {
		cashAccountID = "1000" // Default Cash & Cash Equivalents
	}

	// Rule 2: Invoice Payment (ISSUED -> PAID)
	// DEBIT: cashAccountID -> Payment Amount
	// CREDIT: 1200 (Accounts Receivable) -> Payment Amount
	lines := []*pb.EntryLine{
		{
			AccountId: cashAccountID,
			Debit:     paymentAmount,
		},
		{
			AccountId: "1200",
			Credit:    paymentAmount,
		},
	}

	req := &pb.CreateJournalEntryRequest{
		Context: orgCtx,
		Entry: &pb.JournalEntry{
			Id:     entryID,
			OrgId:  invoice.OrgId,
			Date:   timestamppb.New(paymentDate),
			Memo:   fmt.Sprintf("Invoice Payment - %s for Customer %s", invoice.Id, invoice.CustomerId),
			Lines:  lines,
		},
	}

	_, err = p.ledgerClient.CreateJournalEntry(ctx, req)
	if err != nil {
		return "", fmt.Errorf("ledger integration failed: %w", err)
	}

	return entryID, nil
}

func (p *GrpcLedgerPoster) PostBillPosting(ctx context.Context, bill *pb.Bill) (string, error) {
	orgCtx, err := extractOrgContext(ctx)
	if err != nil {
		return "", err
	}

	entryID := uuid.New().String()

	// Rule 3: Bill Posting (DRAFT -> OPEN)
	// DEBIT: Each Line's account_id (e.g. 5200) -> Line Amount
	// CREDIT: 2000 (Accounts Payable) -> Total Bill Amount
	lines := make([]*pb.EntryLine, 0, len(bill.Lines)+1)

	// Debit Legs
	for _, line := range bill.Lines {
		lines = append(lines, &pb.EntryLine{
			AccountId: line.AccountId,
			Debit:     line.Amount,
		})
	}

	// Credit Leg
	lines = append(lines, &pb.EntryLine{
		AccountId: "2000",
		Credit:    bill.Amount,
	})

	req := &pb.CreateJournalEntryRequest{
		Context: orgCtx,
		Entry: &pb.JournalEntry{
			Id:     entryID,
			OrgId:  bill.OrgId,
			Date:   bill.BillDate,
			Memo:   fmt.Sprintf("Bill Entry - %s from Vendor %s", bill.Id, bill.VendorId),
			Lines:  lines,
		},
	}

	_, err = p.ledgerClient.CreateJournalEntry(ctx, req)
	if err != nil {
		return "", fmt.Errorf("ledger integration failed: %w", err)
	}

	return entryID, nil
}

func (p *GrpcLedgerPoster) PostBillPayment(ctx context.Context, bill *pb.Bill, paymentAmount *pb.Money, paymentDate time.Time, cashAccountID string) (string, error) {
	orgCtx, err := extractOrgContext(ctx)
	if err != nil {
		return "", err
	}

	entryID := uuid.New().String()
	if cashAccountID == "" {
		cashAccountID = "1000" // Default Cash & Cash Equivalents
	}

	// Rule 4: Bill Payment (OPEN -> PAID)
	// DEBIT: 2000 (Accounts Payable) -> Payment Amount
	// CREDIT: cashAccountID -> Payment Amount
	lines := []*pb.EntryLine{
		{
			AccountId: "2000",
			Debit:     paymentAmount,
		},
		{
			AccountId: cashAccountID,
			Credit:    paymentAmount,
		},
	}

	req := &pb.CreateJournalEntryRequest{
		Context: orgCtx,
		Entry: &pb.JournalEntry{
			Id:     entryID,
			OrgId:  bill.OrgId,
			Date:   timestamppb.New(paymentDate),
			Memo:   fmt.Sprintf("Bill Payment - %s to Vendor %s", bill.Id, bill.VendorId),
			Lines:  lines,
		},
	}

	_, err = p.ledgerClient.CreateJournalEntry(ctx, req)
	if err != nil {
		return "", fmt.Errorf("ledger integration failed: %w", err)
	}

	return entryID, nil
}
```

---

#### Distributed Consistency & Error Boundaries

##### Synchronous Consistency Workflow:
To guarantee that local service database states (invoice status, payments recorded) match ledger general entries without risking silent desynchronization, transitions must be handled inside an atomic, rollback-resilient process:

```go
func (s *InvoiceServer) PayInvoice(ctx context.Context, req *pb.PayInvoiceRequest) (*pb.PayInvoiceResponse, error) {
	// 1. Validation phase (outside transaction locks to minimize hold-time)
	invoice, err := s.repo.GetInvoice(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	
	unpaidBalance, err := s.repo.GetUnpaidBalance(ctx, req.Id)
	if err != nil {
		return nil, err
	}

	if err := s.validator.ValidateInvoicePayment(ctx, invoice, req.PaymentAmount, unpaidBalance); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid payment parameter: %v", err)
	}

	var journalEntryID string

	// 2. Transact DB and Synchronous gRPC call
	err = s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		// Note: The transaction holds the local postgres lock, enabling rollback on network failure.
		
		// Post journal entry to Ledger Service Client
		entryID, postErr := s.ledgerPoster.PostInvoicePayment(ctx, invoice, req.PaymentAmount, req.PaymentDate.AsTime(), req.CashAccountId)
		if postErr != nil {
			// If downstream network client returns error, returning it rolls back the entire postgres transaction
			return fmt.Errorf("ledger posting failed: %w", postErr)
		}
		journalEntryID = entryID

		// Persist payment mapping locally
		_, dbErr := s.repo.RecordPaymentWithTx(ctx, tx, req.Id, req.PaymentAmount, req.PaymentDate.AsTime(), journalEntryID)
		if dbErr != nil {
			return dbErr
		}

		// Calculate remaining balance inside transaction
		newUnpaidUnits := unpaidBalance.Amount - req.PaymentAmount.Amount
		if newUnpaidUnits == 0 {
			updateErr := s.repo.UpdateInvoiceStatusWithTx(ctx, tx, req.Id, pb.InvoiceStatus_INVOICE_STATUS_PAID)
			if updateErr != nil {
				return updateErr
			}
			invoice.Status = pb.InvoiceStatus_INVOICE_STATUS_PAID
		}

		return nil
	})

	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to record payment: %v", err)
	}

	return &pb.PayInvoiceResponse{
		Invoice:        invoice,
		JournalEntryId: journalEntryID,
	}, nil
}
```

---

## 5. Verification & Testing Seams

Tests are organized into distinct test seams to isolate and verify database RLS policies, business rule maths, and double-entry integration paths.

### 5.1 Unit Tests (Validation & Logic Seam)
Unit tests in `validator_test.go` verify:
- **Calculation Accuracy**: Validates that any invoice or bill line item quantity, unit price, and computed amount multiplies correctly. Ensure sum checks assert exactly: `sum(lines.amount) == document.amount`.
- **Chronological Assertions**: Verify that the validator throws errors when `due_date` is configured before `issue_date` or `bill_date`, or when `payment_date` is configured before document date.
- **UUID Format Isolation**: Tests that the validator blocks invalid formatted UUID strings for customer/vendor constraints.

### 5.2 RLS Integration Tests (Security Isolation Seam)
Integration tests with direct PostgreSQL connections verify tenant isolation rules:
- **Seed Phase**: Populate `invoices` and `bills` for both `Tenant-X` and `Tenant-Y` bypass-style.
- **Enforcement Check**: Bind the transaction context using `SET LOCAL app.current_org_id = 'Tenant-X'`.
- **Assert Read Boundaries**: Execute queries against `invoices` or `bills`. Assert that `Tenant-Y` rows are completely invisible.
- **Assert Write Boundaries**: Attempt an insertion or update modifying a row belonging to `Tenant-Y` while bound to `Tenant-X`. Verify that PostgreSQL returns a policy violation error.
- **Cascade Policies Check**: Assert that cascading deletes from RLS policy (e.g. deleting an invoice removes lines) work under tenant scopes, and lines are protected via parent exists checks.

### 5.3 Cross-Service Ledger Client Integration Tests (Ledger Seam)
Tests with standard mocking frameworks verify the exact mapping payloads:
- **Mock Ledger Client**: Establish a mock `LedgerServiceClient` using standard gRPC mocks.
- **Transition Watch**: Trigger invoice status transition (Draft ➔ Issued) and assert that `PostInvoiceIssuance` generates the correct journal entry:
  - Generates exactly one debit leg for Account `1200` matching the invoice total.
  - Generates credit legs mapping to line-item accounts.
  - Matches the OrgContext fields from the calling token context.
