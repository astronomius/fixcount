# PRD: Week 4 — Authentication Service & PostgreSQL Row-Level Security (RLS)

## Problem Statement

In a multi-tenant SaaS accounting application, keeping financial data isolated is the highest security priority. If Tenant A can access or write to Tenant B's ledger through API bugs or missing filters, the platform violates privacy regulations and trust is permanently lost. Additionally, users need secure registration, credential verification, and token issuance to access their ledger boundaries.

## Solution

Build the `auth-service` microservice to manage users, organizations, and memberships, issuing JWT tokens with signed tenancy context. Implement defense-in-depth tenant isolation by enabling PostgreSQL **Row-Level Security (RLS)** policies on all financial tables (`journal_entries`, `entry_lines`, `accounts`), forced at the SQL database session level by gRPC interceptors setting session variables.

## User Stories

1. As a new user, I want to register an account and organization, so that the platform initializes my profile and automatically seeds my Chart of Accounts.
2. As a registered user, I want to authenticate with email and password, so that I receive a signed JWT token containing my organization identity and access permissions.
3. As an accountant managing multiple clients, I want to switch my organization context, so that I receive a new JWT token scoped to the target organization.
4. As a tenant administrator, I want to be absolutely sure that no database query can return another tenant's records, even if a backend developer forgets to add a `WHERE org_id = ?` filter.
5. As a security officer, I want my gRPC services to validate the JWT signature, extract the `org_id`, and bind this identifier to the database transaction context.

## Implementation Decisions

### gRPC Contract Extensions (`proto/accounting/v1/auth.proto`)
Introduce `auth.proto` to specify authentication contracts:

```protobuf
syntax = "proto3";

package accounting.v1;

import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

service AuthService {
  rpc Register (RegisterRequest) returns (RegisterResponse);
  rpc Login (LoginRequest) returns (LoginResponse);
  rpc SwitchOrg (SwitchOrgRequest) returns (SwitchOrgResponse);
  rpc ValidateToken (ValidateTokenRequest) returns (ValidateTokenResponse);
}

message RegisterRequest {
  string email = 1;
  string password = 2; // Will be hashed (bcrypt) on server
  string org_name = 3;
}

message RegisterResponse {
  string token = 1;
  string user_id = 2;
  string org_id = 3;
}

message LoginRequest {
  string email = 1;
  string password = 2;
}

message LoginResponse {
  string token = 1;
}

message SwitchOrgRequest {
  OrgContext context = 1; // Existing token context
  string target_org_id = 2;
}

message SwitchOrgResponse {
  string token = 1;
}

message ValidateTokenRequest {
  string token = 1;
}

message ValidateTokenResponse {
  bool valid = 1;
  OrgContext context = 2;
}
```

### Auth Service Layout (`/backend-services/auth`)
- Postgres migration schemas:
  - `users`: `id` (UUID, PK), `email` (varchar, unique), `password_hash` (varchar), `created_at` (timestamptz).
  - `organizations`: `id` (UUID, PK), `name` (varchar), `created_at` (timestamptz).
  - `memberships`: `org_id` (UUID references organizations), `user_id` (UUID references users), `role` (varchar, e.g. "admin", "accountant"), Primary Key `(org_id, user_id)`.
- Use `golang.org/x/crypto/bcrypt` for secure password hashing.
- Issue JWTs signed with HMAC-SHA256 containing: `{ user_id, org_id, role, exp }`.
- Connect to `account-service` client to automatically call `SeedDefaultAccounts` when a new organization is created during registration.

### PostgreSQL Row-Level Security (RLS)
Enable PostgreSQL database-level RLS on all financial tables across microservices.
- **ledger-service RLS Migrations**:
  ```sql
  ALTER TABLE journal_entries ENABLE ROW LEVEL SECURITY;
  ALTER TABLE entry_lines ENABLE ROW LEVEL SECURITY;

  CREATE POLICY tenant_journal_entries_policy ON journal_entries
  USING (org_id = current_setting('app.current_org_id', true));

  CREATE POLICY tenant_entry_lines_policy ON entry_lines
  USING (journal_entry_id IN (
      SELECT id FROM journal_entries WHERE org_id = current_setting('app.current_org_id', true)
  ));
  ```
- **account-service RLS Migrations**:
  ```sql
  ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;

  CREATE POLICY tenant_accounts_policy ON accounts
  USING (org_id = current_setting('app.current_org_id', true));
  ```

### Database Session Binding (gRPC Interceptor)
Every microservice (e.g. `ledger`, `account`) will implement a shared gRPC interceptor that:
1. Validates the JWT token using the `auth-service` client or parsing the cryptographic signature directly.
2. Extracts `org_id` from the token claims.
3. When opening a SQL transaction or executing queries, prepends a local configuration set:
   ```go
   tx, err := db.BeginTx(ctx, nil)
   _, err = tx.ExecContext(ctx, "SET LOCAL app.current_org_id = $1", orgID)
   ```
   Because `SET LOCAL` is scoped only to the current transaction, this guarantees that database connection pool sharing does not bleed session tenant variables to other requests.

## Testing Decisions

### Seam Testing Approach
1. **Unit Tests (Logic Seam)**:
   - Test JWT signing and validation: verify expired tokens are rejected, signature changes are blocked.
   - Test password hashing and verification.
2. **Integration Tests (Security RLS Seam)**:
   - Configure a DB test where:
     - `accounts` table contains records for `Tenant A` and `Tenant B`.
     - Execute a raw query `SELECT * FROM accounts;` with database RLS enabled.
     - Verify that if `app.current_org_id` is set to `Tenant A`, the query returns *only* Tenant A records.
     - Verify that if `app.current_org_id` is empty or set to `Tenant B`, the query returns zero rows or only Tenant B records, proving RLS works and bypasses standard SQL code leaks.
3. **Registration Flow Integration**:
   - Call `AuthService.Register` in a test and verify that `accounts` table in `account-service` is seeded with the default 13 accounts under the newly created organization ID.

## Out of Scope

- Integrating OAuth2 or third-party identity providers (Google, GitHub logins).
- Reset password token email dispatch workflows.
- Organization invitation codes and team registration emails.
