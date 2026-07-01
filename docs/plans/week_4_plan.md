# Week 4 Plan: Authentication Service & PostgreSQL Row-Level Security (RLS)

This plan outlines the strategic checklist, database migrations, authentication cryptography rules, gRPC interceptors, database session-binding mechanisms, testing boundaries, and Definition of Done (DoD) for the **Week 4 Milestone** of the **Self-Accounting Microservices** project.

---

## 1. Overview & Strategy

The primary goal of Week 4 is to establish a secure, multi-tenant isolation layer that guarantees tenant data privacy. In a multi-tenant SaaS accounting application, keeping financial data isolated is the highest security priority. If Tenant A can access or write to Tenant B's ledger due to backend filtering bugs, the system's integrity is broken.

This milestone implements a **defense-in-depth** strategy:
1. **Authentication Service (`auth-service`)**: Manages user registration, organization provisioning, membership management, and login credential verification. It issues signed JSON Web Tokens (JWT) containing cryptographic tenant context (`org_id`, `user_id`, `role`).
2. **PostgreSQL Row-Level Security (RLS)**: Enforces tenant isolation directly in the database. All tables in the `ledger-service` (`journal_entries`, `entry_lines`) and the `account-service` (`accounts`) will have RLS enabled, validating queries against a session-level setting (`app.current_org_id`).
3. **Database Session Binding**: gRPC interceptors validate the JWT, extract the `org_id`, and bind this identifier to the SQL transaction context using `SET LOCAL app.current_org_id = $1` at the start of every transaction.

---

## 2. Directory & Workspace Layout

The components for the Authentication Service, shared interceptors, and RLS migrations will be structured as follows:

```mermaid
graph TD
    root["/ (Root Monorepo)"] --> proto["/proto (Protobuf Contracts)"]
    root --> backend["/backend-services"]
    root --> gowork["go.work"]

    proto --> auth_proto["accounting/v1/auth.proto"]
    proto --> core_proto["accounting/v1/core.proto"]

    backend --> auth["/auth (New Auth Microservice)"]
    backend --> account["/account (Account Service)"]
    backend --> ledger["/ledger (Ledger Service)"]
    backend --> libs["/libs (Shared Library)"]

    auth --> auth_db["auth/db (Migrations & Repository)"]
    auth --> auth_domain["auth/domain (Crypto & Auth Logic)"]
    auth --> auth_server["auth/server (gRPC Handlers)"]

    libs --> authinterceptor["libs/authinterceptor (Shared Interceptor)"]
```

> [!IMPORTANT]
> The new `auth-service` will be registered as a workspace module in the root [go.work](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/go.work) file:
> ```go
> use (
>     ./backend-services/auth
> )
> ```

---

## 3. Step-by-Step Planning Checklist

### Phase 1: Protobuf Schema & Code Generation

- [ ] **Create AuthService Proto Contract**:
  - [ ] Write [proto/accounting/v1/auth.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/auth.proto) declaring the `AuthService` and its respective RPC endpoints:
    - [ ] `Register`: Receives `email`, `password`, and `org_name`. Creates user and organization, seeds Chart of Accounts, and returns a signed JWT.
    - [ ] `Login`: Receives `email` and `password`. Verifies credentials and returns a signed JWT.
    - [ ] `SwitchOrg`: Receives current `OrgContext` and a `target_org_id`. Validates membership and returns a new signed JWT scoped to the target tenant.
    - [ ] `ValidateToken`: Decodes and validates a raw token string, returning its verified `OrgContext`.
  - [ ] Verify standard request/response message formats import and use `OrgContext` from [proto/accounting/v1/core.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/core.proto).
- [ ] **Contract Validation & Formatting**:
  - [ ] Run `buf lint` within the `proto/` directory to ensure zero style or syntax violations.
  - [ ] Run `buf format --diff` to verify formatting compliance.
- [ ] **Generate Go Code**:
  - [ ] Execute `buf generate` in the `proto/` directory.
  - [ ] Confirm generation of `proto/accounting/v1/auth.pb.go` and `proto/accounting/v1/auth_grpc.pb.go`.

---

### Phase 2: Local PostgreSQL Schema Changes

- [ ] **Setup `auth-service` Database Migrations**:
  - [ ] Create a migrations directory at `backend-services/auth/db/migrations`.
  - [ ] **Migration 1 (Up/Down)**: Create authentication schema:
    - [ ] **`users` table**:
      - [ ] `id`: UUID (Primary Key, default `gen_random_uuid()`).
      - [ ] `email`: VARCHAR (Unique, indexed, non-nullable).
      - [ ] `password_hash`: VARCHAR (non-nullable).
      - [ ] `created_at`: TIMESTAMPTZ (non-nullable, default `NOW()`).
    - [ ] **`organizations` table**:
      - [ ] `id`: UUID (Primary Key, default `gen_random_uuid()`).
      - [ ] `name`: VARCHAR (non-nullable).
      - [ ] `created_at`: TIMESTAMPTZ (non-nullable, default `NOW()`).
    - [ ] **`memberships` table**:
      - [ ] `org_id`: UUID (Foreign Key references `organizations(id)` ON DELETE CASCADE).
      - [ ] `user_id`: UUID (Foreign Key references `users(id)` ON DELETE CASCADE).
      - [ ] `role`: VARCHAR (non-nullable, e.g. "admin", "accountant").
      - [ ] Primary Key: `(org_id, user_id)`.
- [ ] **Setup `ledger-service` RLS Migrations**:
  - [ ] Create migration files under `backend-services/ledger/db/migrations/` (e.g. `000004_enable_rls.up.sql`):
    - [ ] Enable RLS on core tables:
      ```sql
      ALTER TABLE journal_entries ENABLE ROW LEVEL SECURITY;
      ALTER TABLE journal_entries FORCE ROW LEVEL SECURITY;

      ALTER TABLE entry_lines ENABLE ROW LEVEL SECURITY;
      ALTER TABLE entry_lines FORCE ROW LEVEL SECURITY;
      ```
    - [ ] Create policies checking tenant context variable `app.current_org_id`:
      ```sql
      CREATE POLICY tenant_journal_entries_policy ON journal_entries
      USING (org_id = current_setting('app.current_org_id', true));

      CREATE POLICY tenant_entry_lines_policy ON entry_lines
      USING (journal_entry_id IN (
          SELECT id FROM journal_entries WHERE org_id = current_setting('app.current_org_id', true)
      ));
      ```
- [ ] **Setup `account-service` RLS Migrations**:
  - [ ] Create migration files under `backend-services/account/db/migrations/` (e.g. `000002_enable_rls.up.sql`):
    - [ ] Enable RLS on `accounts` table:
      ```sql
      ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;
      ALTER TABLE accounts FORCE ROW LEVEL SECURITY;
      ```
    - [ ] Create policy checking tenant context variable `app.current_org_id`:
      ```sql
      CREATE POLICY tenant_accounts_policy ON accounts
      USING (org_id = current_setting('app.current_org_id', true));
      ```

> [!CAUTION]
> **PostgreSQL RLS Bypass Safeguard:** By default, PostgreSQL RLS policies do NOT apply to the table owner (which is the database user migrations and services run as). You **must** execute `ALTER TABLE ... FORCE ROW LEVEL SECURITY;` to guarantee RLS is applied to all database sessions, preventing accidental superuser/owner leaks.

---

### Phase 3: Auth-Service Core Logic & Seeding Integration

- [ ] **Manage Dependencies**:
  - [ ] Add `golang.org/x/crypto` (for bcrypt) and a JWT package (e.g., `github.com/golang-jwt/jwt/v5`) to `backend-services/auth/go.mod`.
- [ ] **Implement Cryptographic Domain Logic**:
  - [ ] **Password Hashing**: Create `backend-services/auth/domain/crypto.go` implementing `HashPassword(password)` (using bcrypt with cost of at least 10 or 12) and `ComparePassword(hash, password)`.
  - [ ] **Token Generator**: Implement JWT generation signing claims `{ user_id, org_id, role, exp }` using HMAC-SHA256 with a secure secret key loaded from environmental variables (`JWT_SECRET`).
- [ ] **Implement AuthService gRPC Handlers**:
  - [ ] **`Register`**:
    - [ ] Insert user, organization, and a default "admin" membership in a single transaction.
    - [ ] Initialize a gRPC client to connect to `account-service` (configured via env variables, e.g., `ACCOUNT_SERVICE_ADDR`).
    - [ ] Call `SeedDefaultAccounts` on `account-service` passing the newly created `org_id` inside the request metadata context.
    - [ ] Generate and return the JWT token.
  - [ ] **`Login`**:
    - [ ] Fetch user record by email, verify the bcrypt password hash.
    - [ ] Fetch user's active membership(s). If multiple memberships exist, default to the first one or require organization selection.
    - [ ] Generate and return the JWT token.
  - [ ] **`SwitchOrg`**:
    - [ ] Extract user ID from the active JWT context.
    - [ ] Query the database to verify if the user has an active membership in the proposed `target_org_id`.
    - [ ] If membership exists, generate and return a new JWT token scoped to the target organization. If not, return `codes.PermissionDenied`.
  - [ ] **`ValidateToken`**:
    - [ ] Parse the raw token string and verify the signature and expiration time.
    - [ ] If valid, return `OrgContext` containing `org_id`, `user_id`, and `role`. If invalid, return a gRPC authentication error.

---

### Phase 4: gRPC Interceptor & Database Session Binding

- [ ] **Create Shared Auth Interceptor Library**:
  - [ ] Initialize module/package `backend-services/libs/authinterceptor`.
  - [ ] Implement `UnaryServerInterceptor` and `StreamServerInterceptor` to intercept requests:
    - [ ] **Bypass List**: Skip authentication check for open RPC methods (`AuthService/Register`, `AuthService/Login`, `AuthService/ValidateToken`).
    - [ ] **Token Extraction**: Extract the JWT bearer token from the `authorization` key in the incoming gRPC request metadata (`metadata.FromIncomingContext(ctx)`).
    - [ ] **Token Validation**: Call `AuthService.ValidateToken` or perform direct local validation via the shared secret. If verification fails, reject immediately with `codes.Unauthenticated`.
    - [ ] **Context Injection**: Store the extracted `org_id`, `user_id`, and `role` inside the Go context (`context.WithValue(ctx, key, val)`) so downstream repository methods can read them.
- [ ] **Implement Database Session Binding in Repositories**:
  - [ ] For every repository database query or write operation:
    - [ ] Extract the `org_id` from the Go context.
    - [ ] **Strict Session Binding Constraint**: Ensure all read/write queries to RLS-enabled tables run inside an active SQL transaction.
    - [ ] Immediately after starting the transaction, prepended by:
      ```go
      tx, err := db.BeginTx(ctx, nil)
      if err != nil {
          return err
      }
      defer tx.Rollback()

      // Fetch org_id from context
      orgID, ok := ctx.Value(OrgIDContextKey).(string)
      if !ok || orgID == "" {
          return status.Errorf(codes.Unauthenticated, "missing tenant context in database transaction")
      }

      // Bind setting to current transaction transaction pool
      _, err = tx.ExecContext(ctx, "SET LOCAL app.current_org_id = $1", orgID)
      if err != nil {
          return err
      }
      ```
    - [ ] Perform repository query execution (e.g. `SELECT` or `INSERT`) within the `tx` boundary and commit.

---

### Phase 5: Testing Seams & Verification

- [ ] **Unit Tests (Logic Seam)**:
  - [ ] Create `backend-services/auth/domain/crypto_test.go` verifying:
    - [ ] Password hashes successfully; identical passwords produce unique salts/hashes.
    - [ ] Incorrect passwords fail verification.
    - [ ] Expired JWT tokens are rejected.
    - [ ] Tampered signatures or altered claims in JWT payloads fail validation.
- [ ] **Integration Tests (Security RLS Isolation Seam)**:
  - [ ] Implement repository-level integration tests in both `account-service` and `ledger-service`:
    - [ ] Create two dummy organizations: `Tenant A` and `Tenant B`.
    - [ ] **Write Isolation Test**:
      - [ ] Start a transaction with context bound to `Tenant A` (`SET LOCAL app.current_org_id = 'Tenant-A'`).
      - [ ] Insert a record into `accounts` or `journal_entries` with `org_id = 'Tenant-B'`.
      - [ ] Verify the insert is rejected by the database RLS policies.
    - [ ] **Read Isolation Test**:
      - [ ] Seed records directly under both `Tenant-A` and `Tenant-B` in test databases (using a bypass or system connection).
      - [ ] Execute `SELECT * FROM accounts` inside a transaction bound to `Tenant-A`.
      - [ ] Assert that the returned rows contain **only** Tenant A records, and that Tenant B records are filtered out.
      - [ ] Repeat verification for `Tenant-B`.
      - [ ] Verify that running queries with an empty/unset session variable returns zero rows.
- [ ] **End-to-End Registration & Seeding Test**:
  - [ ] Write integration test triggering `AuthService.Register`.
  - [ ] Verify that:
    - [ ] `users`, `organizations`, and `memberships` tables are populated in the database.
    - [ ] The `SeedDefaultAccounts` call succeeds on `account-service`.
    - [ ] Querying the `accounts` table using the registered `org_id` context returns exactly 13 default seeded IFRS accounts.

---

## 4. Definition of Done (DoD)

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **Contracts** | `AuthService` protobuf definitions are compiled and accessible | `buf lint` passes; `buf generate` creates Go modules cleanly |
| **Migrations** | Auth service schema is deployed; RLS is enabled and forced on ledger/account services | Database checks show RLS policies active and `FORCE ROW LEVEL SECURITY` set on `accounts`, `journal_entries`, and `entry_lines` |
| **Cryptology** | Strong hashing and secure token validation are enforced | `crypto_test.go` confirms bcrypt hashes correct credentials and JWT validates signature, expiration, and claims |
| **Interceptor & Session Binding** | gRPC requests automatically validate token and inject session-level variable `app.current_org_id` | Integration tests confirm all repository SQL commands run in transaction setting `app.current_org_id` |
| **RLS Isolation** | Queries automatically filter records by tenant, preventing cross-tenant reads or writes | Integration tests confirm `Tenant A` cannot view or insert records for `Tenant B` even when calling flat queries |
| **Registration Flow** | Registration provisions organization and initiates default accounts seeding | Test runs registration and checks that 13 accounts are initialized under the new org ID |
| **Build Stability** | Monorepo compiles cleanly with all services hooked | `go build ./...` from the root directory runs and exits with code 0 |

---

## 5. Out of Scope for Week 4

To focus entirely on baseline authentication and database-level RLS boundaries:
- **Third-Party Identity Providers**: Integrating with Google, GitHub, or OAuth2 workflows is out of scope.
- **Dynamic Policy Role-based Table Restrictions**: Restricting table operations based on roles (e.g. preventing users with the role "accountant" from editing logs while allowing "admin") in RLS is deferred. All users with a valid membership in an organization share the same row visibility.
- **Credential Recovery**: Email dispatch and password reset flows are out of scope.
