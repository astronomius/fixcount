# PRD: Week 3 — Chart of Accounts Service & IFRS Seeding Engine

## Problem Statement

As a tenant administrator setting up a new business, I need a default, compliant financial structure (Chart of Accounts) populated instantly. I also need to customize this structure by creating, updating, or deleting accounts in a hierarchical ledger tree (Assets, Liabilities, Equity, Revenue, Expenses) without causing database schema mismatches, duplicate account codes, or circular parent-child dependency loops.

## Solution

Build the `account-service` microservice exposing a gRPC contract for Chart of Accounts CRUD operations. The service will manage a dedicated `accounts` table in PostgreSQL, run hierarchical checks (detecting circular parent-child relationships), and implement an automated seeding engine executing when a new tenant organization is initialized.

## User Stories

1. As a tenant accountant, I want a standard Chart of Accounts populated automatically when my organization is initialized, so that I don't have to configure basic accounting accounts manually.
2. As a tenant administrator, I want to create a sub-account under an existing parent account, so that I can track sub-categories of assets or expenses (e.g., Cash -> Petty Cash).
3. As a ledger controller, I want the system to block any duplicate account codes within the same organization, so that each ledger entry maps unambiguously to a single account.
4. As a developer, I want the system to reject parent-child relationships that form a circular reference (e.g., Account A -> Account B -> Account A), so that recursive hierarchical queries do not crash the database or stack trace.
5. As an auditor, I want to query a nested tree of accounts using standard IFRS classes (Assets, Liabilities, Equity, Revenue, Expenses), so that I can verify account structures conform to international standards.

## Implementation Decisions

### gRPC Contract Extensions (`proto/accounting/v1/account.proto`)
Declare the `AccountService` and respective requests:

```protobuf
syntax = "proto3";

package accounting.v1;

import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

service AccountService {
  rpc CreateAccount (CreateAccountRequest) returns (CreateAccountResponse);
  rpc GetAccount (GetAccountRequest) returns (GetAccountResponse);
  rpc UpdateAccount (UpdateAccountRequest) returns (UpdateAccountResponse);
  rpc DeleteAccount (DeleteAccountRequest) returns (DeleteAccountResponse);
  rpc ListAccounts (ListAccountsRequest) returns (ListAccountsResponse);
  rpc SeedDefaultAccounts (SeedDefaultAccountsRequest) returns (SeedDefaultAccountsResponse);
}

message CreateAccountRequest {
  OrgContext context = 1;
  Account account = 2;
}

message CreateAccountResponse {
  Account account = 1;
}

message GetAccountRequest {
  OrgContext context = 1;
  string id = 2;
}

message GetAccountResponse {
  Account account = 1;
}

message UpdateAccountRequest {
  OrgContext context = 1;
  Account account = 2;
}

message UpdateAccountResponse {
  Account account = 1;
}

message DeleteAccountRequest {
  OrgContext context = 1;
  string id = 2;
}

message DeleteAccountResponse {
  bool success = 1;
}

message ListAccountsRequest {
  OrgContext context = 1;
  AccountType type_filter = 2; // Optional, lists all if unspecified
}

message ListAccountsResponse {
  repeated Account accounts = 1;
}

message SeedDefaultAccountsRequest {
  OrgContext context = 1; // Seeds standard IFRS template under the tenant org
}

message SeedDefaultAccountsResponse {
  repeated Account seeded_accounts = 1;
}
```

### Account Service Layout (`/backend-services/account`)
- Setup Postgres connection.
- Migration scripts:
  - `accounts`: `id` (UUID, PK), `org_id` (varchar, index), `code` (varchar, index), `name` (varchar), `type` (varchar/integer), `parent_id` (UUID reference to `accounts` with restrict delete to prevent orphaned records).
  - Unique Constraint: `UNIQUE(org_id, code)` to prevent code duplicates within the same company.

### Hierarchical Tree Integrity & Validations
1. **No Code Duplicates**: Enforce unique code checks per organization.
2. **IFRS Formatting**: Codes must contain only numeric characters (e.g. Cash: "1000", AP: "2000").
3. **Hierarchy Validation**:
   - Check if the parent account belongs to the same organization.
   - Detect circular dependencies: When setting a parent ID, run a recursive query to verify that the target parent does not eventually refer back to the child itself.
4. **Account Deletion Safeguards**:
   - Reject deletion if the account has active sub-accounts (must delete children first).
   - In Week 4+, we will reject deletion if there are active journal entries referencing the account.

### Default IFRS Accounts Template
When `SeedDefaultAccounts` is triggered, the engine inserts the standard IFRS template:
* **Assets (1000-1999)**:
  * `1000` Cash & Cash Equivalents
  * `1200` Accounts Receivable
  * `1500` Inventory
* **Liabilities (2000-2999)**:
  * `2000` Accounts Payable
  * `2200` Accrued Expenses
* **Equity (3000-3999)**:
  * `3000` Share Capital
  * `3500` Retained Earnings
* **Revenue (4000-4999)**:
  * `4000` Sales Revenue
  * `4200` Other Income
* **Expenses (5000-5999)**:
  * `5000` Cost of Goods Sold (COGS)
  * `5100` Salary & Wages
  * `5200` Rent Expense
  * `5300` Utilities Expense

## Testing Decisions

### Seam Testing Approach
1. **Unit Tests (Logic Seam)**:
   - Verify circular reference checker: Create a mock repo and write checks ensuring cycles (e.g., A -> B -> C -> A) are blocked.
   - Verify code format validation.
2. **Integration Tests (Database Seam)**:
   - Integration tests in PostgreSQL utilizing recursive CTEs (`WITH RECURSIVE`) to assert full nested hierarchical retrievals work cleanly.
   - Assert `UNIQUE(org_id, code)` constraint triggers error and rolls back transaction.

## Out of Scope

- Checking journal entries in `ledger-service` before deleting accounts (this cross-service communication requires gRPC coordination, which is scheduled for Week 8).
- Multi-language accounts localization translation.
