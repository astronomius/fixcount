# Architectural Blueprint: Week 3 — Chart of Accounts Service & IFRS Seeding Engine

This blueprint provides the exact architectural specification for the Week 3 milestone of the **Self-Accounting Microservices** project. It specifies the monorepo workspace alignment, Protobuf configurations, SQL migrations, recursive cycle-detection CTEs, validation engine rules, and seeding engine specifications under **Option B** directory layout.

---

## 1. Project Directory Layout (Option B Extensions)

This directory map extends the Option B workspace layout to include all files created or modified during the Week 3 implementation phase.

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
│           ├── ledger.proto                            # LedgerService contract definition
│           └── account.proto                           # NEW: AccountService contract definition
├── backend-services/                                   # Go microservices root directory
│   ├── libs/                                           # Shared backend libraries and utilities
│   │   ├── go.mod
│   │   └── duckdb-benchmark/
│   │       ├── main.go
│   │       └── benchmark_test.go
│   ├── ledger/                                         # Double-entry ledger engine service
│   │   └── ...
│   └── account/                                        # NEW: Chart of Accounts service
│       ├── go.mod
│       ├── main.go                                     # Server entrypoint
│       ├── db/                                         # Storage and persistence layer
│       │   ├── repository.go                           # PostgreSQL account repository
│       │   ├── repository_test.go                      # Integration tests for hierarchy & constraints
│       │   └── migrations/                             # DDL schemas (Up/Down)
│       │       ├── 000001_create_accounts.up.sql       # Up script creating accounts table
│       │       └── 000001_create_accounts.down.sql     # Down script tearing down accounts
│       ├── domain/                                     # Core business logic validations & seeding
│       │   ├── validator.go                            # Account hierarchy validator rules
│       │   ├── validator_test.go                       # Unit tests checking formats, cycles, tenants
│       │   ├── seeding.go                              # Seeding engine for default IFRS template
│       │   └── seeding_test.go                         # Seeding engine idempotency unit/integration tests
│       └── server/
│           └── handler.go                              # gRPC handler mapping calls to domain/repository
└── docs/
    ├── prds/
    │   ├── week_1_prd.md
    │   ├── week_2_prd.md
    │   └── week_3_prd.md
    ├── plans/
    │   ├── week_1_plan.md
    │   ├── week_2_plan.md
    │   └── week_3_plan.md
    └── blueprints/
        ├── week_1_blueprint.md
        ├── week_2_blueprint.md
        └── week_3_blueprint.md                         # This file
```

---

## 2. Protobuf Schema Contract

Defined in [account.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/account.proto), this file declares the `AccountService` contract endpoints and related request/response payloads:

```protobuf
syntax = "proto3";

package accounting.v1;

import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

// Service responsible for Chart of Accounts management and default bootstrapping.
service AccountService {
  // Creates a new ledger account.
  rpc CreateAccount (CreateAccountRequest) returns (CreateAccountResponse);

  // Retrieves an account by its unique identifier.
  rpc GetAccount (GetAccountRequest) returns (GetAccountResponse);

  // Updates mutable account details and structural hierarchical placement.
  rpc UpdateAccount (UpdateAccountRequest) returns (UpdateAccountResponse);

  // Removes an account, verifying deletion safeguards are satisfied.
  rpc DeleteAccount (DeleteAccountRequest) returns (DeleteAccountResponse);

  // Retrieves all accounts for an organization, optionally filtered by type.
  rpc ListAccounts (ListAccountsRequest) returns (ListAccountsResponse);

  // Seeds the standard 13 IFRS accounts template under the tenant organization context.
  rpc SeedDefaultAccounts (SeedDefaultAccountsRequest) returns (SeedDefaultAccountsResponse);
}

// Request parameters for creating a new ledger account.
message CreateAccountRequest {
  OrgContext context = 1;
  Account account = 2;
}

// Response returned upon successful validation and creation of a ledger account.
message CreateAccountResponse {
  Account account = 1;
}

// Request parameters for retrieving an account.
message GetAccountRequest {
  OrgContext context = 1;
  string id = 2;
}

// Response returned with the requested ledger account details.
message GetAccountResponse {
  Account account = 1;
}

// Request parameters for updating an existing ledger account.
message UpdateAccountRequest {
  OrgContext context = 1;
  Account account = 2;
}

// Response returned upon successful validation and modification of a ledger account.
message UpdateAccountResponse {
  Account account = 1;
}

// Request parameters for deleting an account.
message DeleteAccountRequest {
  OrgContext context = 1;
  string id = 2;
}

// Response returned with deletion status.
message DeleteAccountResponse {
  bool success = 1;
}

// Request parameters for listing accounts.
message ListAccountsRequest {
  OrgContext context = 1;
  AccountType type_filter = 2; // Optional, retrieves all types if unspecified
}

// Response returned containing the list of matching accounts.
message ListAccountsResponse {
  repeated Account accounts = 1;
}

// Request parameters for seeding default accounts under the tenant organization.
message SeedDefaultAccountsRequest {
  OrgContext context = 1;
}

// Response returned containing the list of seeded IFRS accounts.
message SeedDefaultAccountsResponse {
  repeated Account seeded_accounts = 1;
}
```

---

## 3. SQL Migration Scripts (DDL Schema)

Migrations are located in the [db/migrations](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/migrations) directory. They establish indexes and strict constraints to guarantee tree integrity.

### 3.1 Migration 1: Accounts Table

*   **Up Script** ([000001_create_accounts.up.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/migrations/000001_create_accounts.up.sql)):
    ```sql
    CREATE TABLE IF NOT EXISTS accounts (
        id UUID PRIMARY KEY,
        org_id VARCHAR(64) NOT NULL,
        code VARCHAR(64) NOT NULL,
        name VARCHAR(255) NOT NULL,
        type INTEGER NOT NULL, -- Maps directly to AccountType enum integer values (1-5)
        parent_id UUID,
        created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
        updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
        
        -- Enforces tenant consistency: an account cannot refer to itself as its own parent
        CONSTRAINT chk_no_self_parent CHECK (parent_id <> id),
        
        -- Restricts deletion of parent accounts if sub-accounts (children) are active
        CONSTRAINT fk_accounts_parent FOREIGN KEY (parent_id) 
            REFERENCES accounts(id) 
            ON DELETE RESTRICT,
            
        -- Enforces account type validation based on protobuf enum mappings (1 to 5)
        CONSTRAINT chk_account_type CHECK (type BETWEEN 1 AND 5),
        
        -- Enforces code uniqueness within the boundaries of a single tenant organization
        CONSTRAINT uq_accounts_org_code UNIQUE (org_id, code)
    );

    -- Indexing for tenant-specific lookups
    CREATE INDEX IF NOT EXISTS idx_accounts_org_id ON accounts(org_id);
    -- Indexing for specific code retrievals (e.g. for duplicates check)
    CREATE INDEX IF NOT EXISTS idx_accounts_code ON accounts(code);
    -- Indexing to speed up hierarchical parent traversals
    CREATE INDEX IF NOT EXISTS idx_accounts_parent_id ON accounts(parent_id);
    ```

*   **Down Script** ([000001_create_accounts.down.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/migrations/000001_create_accounts.down.sql)):
    ```sql
    DROP INDEX IF EXISTS idx_accounts_parent_id;
    DROP INDEX IF EXISTS idx_accounts_code;
    DROP INDEX IF EXISTS idx_accounts_org_id;
    DROP TABLE IF EXISTS accounts;
    ```

---

## 4. SQL Recursive CTE Structure for Cycle-Detection

To prevent circular parent-child dependency loops (e.g., `A` is parent of `B`, `B` is parent of `C`, and `C` is updated to be parent of `A`), a cycle-detection check is executed before any create or update operation that assigns a `parent_id`.

The check traverses **upwards** from the proposed `parent_id` (P) to see if the child ID (X) is found among its ancestors. If `X` is found in the ancestor chain, setting `parent_id` of `X` to `P` would create a cycle.

### 4.1 Recursive SQL Query

The following SQL query determines if a circular reference exists:

```sql
WITH RECURSIVE ancestors AS (
    -- Anchor Member: Select the proposed parent account (P)
    SELECT id, parent_id, org_id
    FROM accounts
    WHERE id = $1 -- Proposed parent_id (P)
    
    UNION ALL
    
    -- Recursive Member: Traverse upwards to select parent of currently selected ancestor
    SELECT a.id, a.parent_id, a.org_id
    FROM accounts a
    INNER JOIN ancestors an ON a.id = an.parent_id
)
SELECT EXISTS (
    -- Detect if the child ID (X) is in the ancestor chain
    SELECT 1 
    FROM ancestors 
    WHERE id = $2 -- Child ID to check (X)
) AS is_circular;
```

### 4.2 Step-by-Step Cycle Detection Flow

```mermaid
graph TD
    start[Client requests UpdateAccount setting parent_id to P for account X] --> check_null{Is parent_id NULL or empty?}
    check_null -- Yes --> save[Allow Save]
    check_null -- No --> query_db[Execute Recursive CTE query using proposed parent_id P and child X]
    query_db --> check_circular{Does the CTE find X in the ancestors of P?}
    check_circular -- Yes --> reject[Reject with FailedPrecondition: Circular dependency detected]
    check_circular -- No --> verify_tenant[Verify parent P belongs to the same org_id as X]
    verify_tenant -- Mismatch --> reject_tenant[Reject with FailedPrecondition: Tenant boundary violation]
    verify_tenant -- Match --> save
```

---

## 5. Go Structural Specifications

### 5.1 Account Validation Engine
Located in [validator.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/validator.go), this package defines the interface, custom error constants, and validation rules for accounts:

```go
package domain

import (
	"context"
	"errors"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

var (
	ErrInvalidCodeFormat   = errors.New("account validation failed: code must contain only numeric characters")
	ErrDuplicateCode       = errors.New("account validation failed: account code already exists in this organization")
	ErrCircularDependency   = errors.New("account validation failed: circular parent-child relationship detected")
	ErrParentTenantMismatch = errors.New("account validation failed: parent account belongs to a different organization")
	ErrDeleteActiveChildren = errors.New("account validation failed: cannot delete account with active sub-accounts")
	ErrOrgContextMismatch   = errors.New("tenant protection violated: organization context ID does not match entity org ID")
	ErrAccountNameRequired  = errors.New("account validation failed: account name cannot be empty")
	ErrAccountTypeRequired  = errors.New("account validation failed: account type must be specified")
)

// AccountValidator defines domain-level rules to safeguard chart of accounts integrity.
type AccountValidator interface {
	// ValidateCreate validates a new account payload before repository insertion.
	ValidateCreate(ctx context.Context, orgCtx *pb.OrgContext, account *pb.Account) error

	// ValidateUpdate validates modifications to an existing account payload, checking for cycles and mismatches.
	ValidateUpdate(ctx context.Context, orgCtx *pb.OrgContext, existing *pb.Account, updated *pb.Account) error

	// ValidateDelete verifies whether an account can be safely removed.
	ValidateDelete(ctx context.Context, orgCtx *pb.OrgContext, accountID string) error
}

// DefaultAccountValidator implements the AccountValidator contract.
type DefaultAccountValidator struct {
	repo AccountRepository
}

// NewAccountValidator returns a new instance of the DefaultAccountValidator.
func NewAccountValidator(repo AccountRepository) AccountValidator {
	return &DefaultAccountValidator{repo: repo}
}
```

### 5.2 Repository Layer Interface
Located in [repository.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/repository.go), this interface encapsulates database operations:

```go
package db

import (
	"context"
	"database/sql"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// AccountRepository manages database transactions and queries for accounts.
type AccountRepository interface {
	// CreateAccount persists a new account record into the database.
	CreateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error)

	// GetAccount retrieves a specific account by its primary key.
	GetAccount(ctx context.Context, orgID string, id string) (*pb.Account, error)

	// GetAccountByCode retrieves a specific account by its unique organization code.
	GetAccountByCode(ctx context.Context, orgID string, code string) (*pb.Account, error)

	// UpdateAccount updates account details (name, code, type, parent_id) in the database.
	UpdateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error)

	// DeleteAccount deletes an account. Expects SQL FOREIGN KEY RESTRICT constraint to block if sub-accounts exist.
	DeleteAccount(ctx context.Context, orgID string, id string) error

	// ListAccounts retrieves a list of accounts filtered by tenant, optionally filtered by type.
	ListAccounts(ctx context.Context, orgID string, typeFilter pb.AccountType) ([]*pb.Account, error)

	// HasAccounts checks if any accounts exist for an organization (used for idempotent seeding).
	HasAccounts(ctx context.Context, orgID string) (bool, error)

	// SeedAccounts writes a list of accounts inside a single atomic transaction.
	SeedAccounts(ctx context.Context, orgID string, accounts []*pb.Account) error

	// CheckCycle executes the recursive CTE query to detect circular dependency loops.
	// Returns true if setting parentID as parent of childID creates a circular relationship.
	CheckCycle(ctx context.Context, proposedParentID string, childID string) (bool, error)

	// HasChildren checks if an account has child sub-accounts in the database.
	HasChildren(ctx context.Context, orgID string, parentID string) (bool, error)
}

// PostgresAccountRepository implements AccountRepository using pg connection.
type PostgresAccountRepository struct {
	db *sql.DB
}

// NewPostgresAccountRepository wraps the database connection pool in a repository struct.
func NewPostgresAccountRepository(db *sql.DB) AccountRepository {
	return &PostgresAccountRepository{db: db}
}
```

### 5.3 Seeding Engine
Located in [seeding.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/seeding.go), this handles default bootstrapping for new tenants:

```go
package domain

import (
	"context"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// AccountSeeder manages tenant initialization with standard compliant IFRS structures.
type AccountSeeder interface {
	// SeedDefaultAccounts executes idempotent seeding of the standard 13 IFRS accounts.
	SeedDefaultAccounts(ctx context.Context, orgCtx *pb.OrgContext) ([]*pb.Account, error)
}

// DefaultAccountSeeder implements the AccountSeeder contract.
type DefaultAccountSeeder struct {
	repo AccountRepository
}

// NewAccountSeeder returns a new instance of the DefaultAccountSeeder.
func NewAccountSeeder(repo AccountRepository) AccountSeeder {
	return &DefaultAccountSeeder{repo: repo}
}

// StandardIFRSTemplate returns the static definitions of the 13 compliant accounts.
var StandardIFRSTemplate = []struct {
	Code string
	Name string
	Type pb.AccountType
}{
	// Assets (1000-1999)
	{"1000", "Cash & Cash Equivalents", pb.AccountType_ACCOUNT_TYPE_ASSET},
	{"1200", "Accounts Receivable", pb.AccountType_ACCOUNT_TYPE_ASSET},
	{"1500", "Inventory", pb.AccountType_ACCOUNT_TYPE_ASSET},
	
	// Liabilities (2000-2999)
	{"2000", "Accounts Payable", pb.AccountType_ACCOUNT_TYPE_LIABILITY},
	{"2200", "Accrued Expenses", pb.AccountType_ACCOUNT_TYPE_LIABILITY},
	
	// Equity (3000-3999)
	{"3000", "Share Capital", pb.AccountType_ACCOUNT_TYPE_EQUITY},
	{"3500", "Retained Earnings", pb.AccountType_ACCOUNT_TYPE_EQUITY},
	
	// Revenue (4000-4999)
	{"4000", "Sales Revenue", pb.AccountType_ACCOUNT_TYPE_REVENUE},
	{"4200", "Other Income", pb.AccountType_ACCOUNT_TYPE_REVENUE},
	
	// Expenses (5000-5999)
	{"5000", "Cost of Goods Sold (COGS)", pb.AccountType_ACCOUNT_TYPE_EXPENSE},
	{"5100", "Salary & Wages", pb.AccountType_ACCOUNT_TYPE_EXPENSE},
	{"5200", "Rent Expense", pb.AccountType_ACCOUNT_TYPE_EXPENSE},
	{"5300", "Utilities Expense", pb.AccountType_ACCOUNT_TYPE_EXPENSE},
}
```

---

## 6. Verification & Testing Seams

Verification strategies map to three critical seams for validation:

| Seam Type | Target Component | File Location | Validation Rule | Command |
| :--- | :--- | :--- | :--- | :--- |
| **Logic Seam** | Core Validator | [validator_test.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/validator_test.go) | Asserts error on: non-numeric codes, parent tenant mismatch, and simulated circular cycles. | `go test ./backend-services/account/domain/...` |
| **Database Seam** | Constraints & CTE | [repository_test.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/..._test.go) | Asserts that `UNIQUE(org_id, code)` rolls back duplicates, and `ON DELETE RESTRICT` blocks parent delete. Verifies recursive CTE cycle detection. | `go test ./backend-services/account/db/...` |
| **Seeding Seam** | Seeding Engine | [seeding_test.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/seeding_test.go) | Asserts that seeding creates exactly 13 accounts and subsequent calls are safe no-ops. | `go test ./backend-services/account/domain/...` |
