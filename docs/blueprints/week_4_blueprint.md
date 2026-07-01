# Architectural Blueprint: Week 4 — Authentication Service & PostgreSQL Row-Level Security (RLS)

This blueprint provides the exact architectural specification for the Week 4 milestone of the **Self-Accounting Microservices** project. It specifies the monorepo workspace alignment, Protobuf configurations, SQL migrations for the new authentication service, database Row-Level Security (RLS) policies for multi-tenant isolation, shared gRPC interceptors, and database transaction session bindings under the **Option B** directory layout.

---

## 1. Project Directory Layout (Option B Extensions)

This directory map extends the Option B workspace layout to include all files created or modified during the Week 4 implementation phase.

```text
. (Workspace Root)
├── go.work                                             # Go workspace (UPDATED: includes ./backend-services/auth)
├── proto/                                              # Protocol Buffer definitions and CLI configs
│   ├── buf.yaml
│   ├── buf.gen.yaml
│   └── accounting/
│       └── v1/
│           ├── core.proto                              # Shared schemas (OrgContext, Money, etc.)
│           ├── ledger.proto                            # LedgerService contract definition
│           ├── account.proto                           # AccountService contract definition
│           └── auth.proto                              # NEW: AuthService contract definition
├── backend-services/                                   # Go microservices root directory
│   ├── libs/                                           # Shared backend libraries and utilities
│   │   ├── go.mod
│   │   ├── go.sum
│   │   └── authinterceptor/                            # NEW: Shared auth interceptor package
│   │       └── interceptor.go                          # Auth validation interceptors and context propagation
│   ├── account/                                        # Chart of Accounts service
│   │   ├── go.mod
│   │   └── db/
│   │       └── migrations/
│   │           ├── 000002_enable_rls.up.sql            # NEW: Enable and force RLS on accounts table
│   │           └── 000002_enable_rls.down.sql          # NEW: Disable RLS on accounts table
│   ├── ledger/                                         # Double-entry ledger engine service
│   │   ├── go.mod
│   │   └── db/
│   │       └── migrations/
│   │           ├── 000004_enable_rls.up.sql            # NEW: Enable and force RLS on ledger tables
│   │           └── 000004_enable_rls.down.sql          # NEW: Disable RLS on ledger tables
│   └── auth/                                           # NEW: Authentication and tenancy microservice
│       ├── go.mod                                      # Auth service dependency management
│       ├── main.go                                     # Server entrypoint
│       ├── db/                                         # Storage and persistence layer
│       │   ├── repository.go                           # PostgreSQL auth repository (users, orgs, memberships)
│       │   └── migrations/                             # DDL schemas (Up/Down)
│       │       ├── 000001_create_auth_schema.up.sql    # UP script creating auth schema tables
│       │       └── 000001_create_auth_schema.down.sql  # DOWN script tearing down auth tables
│       ├── domain/                                     # Core auth business logic and helper operations
│       │   ├── crypto.go                               # Password hashing and JWT generation/validation
│       │   └── crypto_test.go                          # Unit tests verifying cryptographic operations
│       └── server/
│           └── handler.go                              # gRPC handler mapping calls to repository and crypto
└── docs/
    └── blueprints/
        └── week_4_blueprint.md                         # This file
```

### System Architecture and Security Flow

The following diagram illustrates how JWT tokens are processed by the shared interceptor, propagated to downstream services, bound to PostgreSQL transactions, and checked by Row-Level Security policies.

```mermaid
sequenceDiagram
    autonumber
    actor Client
    participant gRPC_Interceptor as gRPC Interceptor (libs/authinterceptor)
    participant AuthService as Auth Service
    participant TargetService as Target Service (Ledger/Account)
    participant Repository as Repository Layer
    participant Database as PostgreSQL DB (RLS)

    Client->>gRPC_Interceptor: gRPC Request (Authorization: Bearer <JWT>)
    alt Bypass Check
        Note over gRPC_Interceptor: If Register/Login/ValidateToken, bypass validation
    else Validate Token
        gRPC_Interceptor->>AuthService: ValidateToken(token) [or verify signature locally]
        AuthService-->>gRPC_Interceptor: OrgContext (org_id, user_id, role)
    end
    
    gRPC_Interceptor->>gRPC_Interceptor: Inject OrgContext into Go context.Context
    gRPC_Interceptor->>TargetService: Forward request with enriched context
    
    TargetService->>Repository: Perform read/write (ctx, query)
    
    Repository->>Database: Begin Transaction
    Repository->>Database: SET LOCAL app.current_org_id = org_id
    Repository->>Database: Execute SQL Query (SELECT/INSERT/UPDATE)
    Note over Database: PostgreSQL RLS compares row's org_id with app.current_org_id
    Database-->>Repository: Query Results (filtered/validated by RLS)
    Repository->>Database: Commit Transaction
    
    Repository-->>TargetService: Return results
    TargetService-->>Client: gRPC Response
```

---

## 2. Protobuf Schema Contract

Defined in [auth.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/auth.proto), this file declares the `AuthService` gRPC contract and related request/response payloads:

```protobuf
syntax = "proto3";

package accounting.v1;

import "accounting/v1/core.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

// Service managing identity, tenant registration, and JWT lifecycle.
service AuthService {
  // Registers a new user and organization, seeds standard IFRS accounts, and returns a session JWT.
  rpc Register (RegisterRequest) returns (RegisterResponse);

  // Authenticates credentials and returns a session JWT.
  rpc Login (LoginRequest) returns (LoginResponse);

  // Switches the tenant organization context and returns a new session JWT if membership is verified.
  rpc SwitchOrg (SwitchOrgRequest) returns (SwitchOrgResponse);

  // Decodes, validates signature/expiration, and extracts claims from a raw JWT.
  rpc ValidateToken (ValidateTokenRequest) returns (ValidateTokenResponse);
}

// Request payload for registering a new tenant user and organization.
message RegisterRequest {
  string email = 1;
  string password = 2; -- Hashed with bcrypt on the server
  string org_name = 3;
}

// Response payload containing session token and identities after registration.
message RegisterResponse {
  string token = 1;
  string user_id = 2;
  string org_id = 3;
}

// Request payload for user authentication.
message LoginRequest {
  string email = 1;
  string password = 2;
}

// Response payload containing session token.
message LoginResponse {
  string token = 1;
}

// Request payload to switch organizational context.
message SwitchOrgRequest {
  OrgContext context = 1; -- Existing token context
  string target_org_id = 2;
}

// Response payload with a new token scoped to the target organization.
message SwitchOrgResponse {
  string token = 1;
}

// Request payload to validate an active session token.
message ValidateTokenRequest {
  string token = 1;
}

// Response payload containing validation result and active OrgContext claims.
message ValidateTokenResponse {
  bool valid = 1;
  OrgContext context = 2;
}
```

---

## 3. SQL Migration Scripts (DDL Schema)

### 3.1 Auth Service Schema Migrations
Located at `backend-services/auth/db/migrations/000001_create_auth_schema.up.sql`, these scripts initialize the user identities, organization contexts, and tenant membership join tables:

```sql
-- Up Migration: 000001_create_auth_schema.up.sql
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS memberships (
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(50) NOT NULL, -- e.g. "admin", "accountant"
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (org_id, user_id)
);

-- Optimize user identity searching and membership index traversals
CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
CREATE INDEX IF NOT EXISTS idx_memberships_user_id ON memberships(user_id);
```

Down migration located at `backend-services/auth/db/migrations/000001_create_auth_schema.down.sql`:

```sql
-- Down Migration: 000001_create_auth_schema.down.sql
DROP TABLE IF EXISTS memberships;
DROP TABLE IF EXISTS organizations;
DROP TABLE IF EXISTS users;
```

---

### 3.2 Row-Level Security (RLS) Migration Policies

> [!CAUTION]
> **PostgreSQL RLS Bypass Safeguard:**
> By default, PostgreSQL Row-Level Security policies do NOT apply to the table owner (which is usually the database user configured in microservices). To guarantee RLS is applied to all database sessions, you must execute `ALTER TABLE ... FORCE ROW LEVEL SECURITY;`. Failing to do so causes tenant data leaks under owner-level connection pools.

#### 3.2.1 Chart of Accounts Service RLS
Located at `backend-services/account/db/migrations/000002_enable_rls.up.sql`:

```sql
-- Up Migration: 000002_enable_rls.up.sql

-- Enable and Force RLS on accounts
ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE accounts FORCE ROW LEVEL SECURITY;

-- Create policy evaluating the session setting "app.current_org_id"
CREATE POLICY tenant_accounts_policy ON accounts
FOR ALL
USING (org_id = current_setting('app.current_org_id', true))
WITH CHECK (org_id = current_setting('app.current_org_id', true));
```

Down migration located at `backend-services/account/db/migrations/000002_enable_rls.down.sql`:

```sql
-- Down Migration: 000002_enable_rls.down.sql
DROP POLICY IF EXISTS tenant_accounts_policy ON accounts;
ALTER TABLE accounts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE accounts DISABLE ROW LEVEL SECURITY;
```

#### 3.2.2 Ledger Service RLS
Located at `backend-services/ledger/db/migrations/000004_enable_rls.up.sql`:

```sql
-- Up Migration: 000004_enable_rls.up.sql

-- Enable and Force RLS on journal_entries and entry_lines
ALTER TABLE journal_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE journal_entries FORCE ROW LEVEL SECURITY;

ALTER TABLE entry_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE entry_lines FORCE ROW LEVEL SECURITY;

-- Create policy for journal_entries checking organization session context
CREATE POLICY tenant_journal_entries_policy ON journal_entries
FOR ALL
USING (org_id = current_setting('app.current_org_id', true))
WITH CHECK (org_id = current_setting('app.current_org_id', true));

-- Create policy for entry_lines. Since entry_lines table has no direct org_id,
-- validation is routed to its parent journal_entries row via an EXISTS check.
CREATE POLICY tenant_entry_lines_policy ON entry_lines
FOR ALL
USING (EXISTS (
    SELECT 1 FROM journal_entries
    WHERE journal_entries.id = entry_lines.journal_entry_id
      AND journal_entries.org_id = current_setting('app.current_org_id', true)
))
WITH CHECK (EXISTS (
    SELECT 1 FROM journal_entries
    WHERE journal_entries.id = entry_lines.journal_entry_id
      AND journal_entries.org_id = current_setting('app.current_org_id', true)
));
```

Down migration located at `backend-services/ledger/db/migrations/000004_enable_rls.down.sql`:

```sql
-- Down Migration: 000004_enable_rls.down.sql
DROP POLICY IF EXISTS tenant_entry_lines_policy ON entry_lines;
DROP POLICY IF EXISTS tenant_journal_entries_policy ON journal_entries;

ALTER TABLE entry_lines NO FORCE ROW LEVEL SECURITY;
ALTER TABLE entry_lines DISABLE ROW LEVEL SECURITY;

ALTER TABLE journal_entries NO FORCE ROW LEVEL SECURITY;
ALTER TABLE journal_entries DISABLE ROW LEVEL SECURITY;
```

---

## 4. Go Structural Specifications

### 4.1 Auth Service Repository
Located in `backend-services/auth/db/repository.go`, this package abstracts storage structures and transactions:

```go
package db

import (
	"context"
	"database/sql"
	"time"
)

// User represents the persistent user structure.
type User struct {
	ID           string    `db:"id"`
	Email        string    `db:"email"`
	PasswordHash string    `db:"password_hash"`
	CreatedAt    time.Time `db:"created_at"`
}

// Organization represents the persistent tenant context.
type Organization struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

// Membership represents the user-tenant association.
type Membership struct {
	OrgID     string    `db:"org_id"`
	UserID    string    `db:"user_id"`
	Role      string    `db:"role"`
	CreatedAt time.Time `db:"created_at"`
}

// AuthRepository defines database interactions for authentication and registration.
type AuthRepository interface {
	// CreateUser persists a user with email and hashed password.
	CreateUser(ctx context.Context, email, passwordHash string) (*User, error)

	// CreateOrganization persists a tenant organization profile.
	CreateOrganization(ctx context.Context, name string) (*Organization, error)

	// CreateMembership links a user to an organization with a specific role.
	CreateMembership(ctx context.Context, orgID, userID, role string) (*Membership, error)

	// RegisterTenant handles user, organization, and membership creation in a single transaction.
	RegisterTenant(ctx context.Context, email, passwordHash, orgName string) (*User, *Organization, error)

	// GetUserByEmail locates a user profile using their email address.
	GetUserByEmail(ctx context.Context, email string) (*User, error)

	// GetUserMemberships retrieves all tenant affiliations for a given user.
	GetUserMemberships(ctx context.Context, userID string) ([]*Membership, error)

	// VerifyMembership validates that a user is affiliated with the target organization.
	VerifyMembership(ctx context.Context, userID, orgID string) (*Membership, error)
}

// PostgresAuthRepository implements the AuthRepository interface.
type PostgresAuthRepository struct {
	db *sql.DB
}

// NewPostgresAuthRepository creates a new Postgres repository instance.
func NewPostgresAuthRepository(db *sql.DB) AuthRepository {
	return &PostgresAuthRepository{db: db}
}
```

---

### 4.2 Cryptographic & JWT Tokens Helpers
Located in `backend-services/auth/domain/crypto.go`, this package manages secrets, bcrypt encryption, and HMAC-SHA256 JWT claims:

```go
package domain

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrInvalidToken = errors.New("authentication token is invalid or tampered")
	ErrExpiredToken = errors.New("authentication token has expired")
)

// TokenClaims holds tenant context embedded inside the signed JWT.
type TokenClaims struct {
	UserID string `json:"user_id"`
	OrgID  string `json:"org_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// CryptoManager defines utility boundaries for password hashing and JWT encoding.
type CryptoManager interface {
	// HashPassword encrypts a plain password text using bcrypt.
	HashPassword(password string) (string, error)

	// ComparePassword validates a plaintext password against a stored bcrypt hash.
	ComparePassword(hash, password string) error

	// GenerateJWT issues a new signed HMAC-SHA256 token scoped to the tenant.
	GenerateJWT(userID, orgID, role string) (string, error)

	// ValidateJWT decodes, verifies the signature/expiry, and returns claims.
	ValidateJWT(tokenStr string) (*TokenClaims, error)
}

// BcryptHMACCryptoManager implements the CryptoManager interface.
type BcryptHMACCryptoManager struct {
	jwtSecret     []byte
	tokenDuration time.Duration
	bcryptCost    int
}

// NewBcryptHMACCryptoManager returns an configured crypto manager instance.
func NewBcryptHMACCryptoManager(secret string, duration time.Duration, cost int) CryptoManager {
	return &BcryptHMACCryptoManager{
		jwtSecret:     []byte(secret),
		tokenDuration: duration,
		bcryptCost:    cost,
	}
}
```

---

### 4.3 gRPC Authentication Interceptors
Located in `backend-services/libs/authinterceptor/interceptor.go`, this package manages shared gRPC server request processing and Go Context propagation:

```go
package authinterceptor

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

type contextKey string

const (
	orgIDKey  contextKey = "org_id"
	userIDKey contextKey = "user_id"
	roleKey   contextKey = "role"
)

// Context Helper Utilities
func ContextWithOrgContext(ctx context.Context, orgCtx *pb.OrgContext) context.Context {
	ctx = context.WithValue(ctx, orgIDKey, orgCtx.OrgId)
	ctx = context.WithValue(ctx, userIDKey, orgCtx.UserId)
	return context.WithValue(ctx, roleKey, orgCtx.Role)
}

func OrgIDFromContext(ctx context.Context) (string, bool) {
	val, ok := ctx.Value(orgIDKey).(string)
	return val, ok
}

func UserIDFromContext(ctx context.Context) (string, bool) {
	val, ok := ctx.Value(userIDKey).(string)
	return val, ok
}

func RoleFromContext(ctx context.Context) (string, bool) {
	val, ok := ctx.Value(roleKey).(string)
	return val, ok
}

// AuthInterceptor verifies JWTs and extracts tenant contexts.
type AuthInterceptor struct {
	authClient    pb.AuthServiceClient
	bypassMethods map[string]bool
}

// NewAuthInterceptor builds the interceptor with a list of open bypass methods.
func NewAuthInterceptor(client pb.AuthServiceClient, bypassMethods []string) *AuthInterceptor {
	bypassMap := make(map[string]bool)
	for _, m := range bypassMethods {
		bypassMap[strings.ToLower(m)] = true
	}
	return &AuthInterceptor{
		authClient:    client,
		bypassMethods: bypassMap,
	}
}

// UnaryServerInterceptor handles single gRPC message verification checks.
func (a *AuthInterceptor) UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		if a.shouldBypass(info.FullMethod) {
			return handler(ctx, req)
		}

		orgCtx, err := a.validateTokenFromMetadata(ctx)
		if err != nil {
			return nil, err
		}

		return handler(ContextWithOrgContext(ctx, orgCtx), req)
	}
}

// StreamServerInterceptor handles streaming gRPC verification checks.
func (a *AuthInterceptor) StreamServerInterceptor() grpc.StreamServerInterceptor {
	return func(
		srv interface{},
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		if a.shouldBypass(info.FullMethod) {
			return handler(srv, ss)
		}

		orgCtx, err := a.validateTokenFromMetadata(ss.Context())
		if err != nil {
			return err
		}

		// Wrap server stream context to inject tenant data context
		wrappedStream := &wrappedServerStream{
			ServerStream: ss,
			ctx:          ContextWithOrgContext(ss.Context(), orgCtx),
		}

		return handler(srv, wrappedStream)
	}
}

func (a *AuthInterceptor) shouldBypass(method string) bool {
	return a.bypassMethods[strings.ToLower(method)]
}

func (a *AuthInterceptor) validateTokenFromMetadata(ctx context.Context) (*pb.OrgContext, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing request metadata")
	}

	authHeaders := md.Get("authorization")
	if len(authHeaders) == 0 {
		return nil, status.Error(codes.Unauthenticated, "authorization token is required")
	}

	tokenParts := strings.Split(authHeaders[0], " ")
	if len(tokenParts) != 2 || strings.ToLower(tokenParts[0]) != "bearer" {
		return nil, status.Error(codes.Unauthenticated, "authorization header format must be Bearer <token>")
	}

	resp, err := a.authClient.ValidateToken(ctx, &pb.ValidateTokenRequest{Token: tokenParts[1]})
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "token validation failed: %v", err)
	}

	if !resp.Valid || resp.Context == nil {
		return nil, status.Error(codes.Unauthenticated, "invalid token credentials")
	}

	return resp.Context, nil
}

type wrappedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (w *wrappedServerStream) Context() context.Context {
	return w.ctx
}
```

---

### 4.4 Database Transaction Session Bindings

To enforce PostgreSQL Row-Level Security without duplicating connection pool configuration boilerplate across every repository method, services use the `TransactionManager` pattern. This manager encapsulates the session life cycle, extracting the client `org_id` from the Go context and executing `SET LOCAL app.current_org_id` inside an atomic transaction block:

```go
package db

import (
	"context"
	"database/sql"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
)

// TransactionManager handles RLS transaction scoping and execution.
type TransactionManager struct {
	db *sql.DB
}

// NewTransactionManager returns a transaction execution manager.
func NewTransactionManager(db *sql.DB) *TransactionManager {
	return &TransactionManager{db: db}
}

// ExecuteInTx wraps query blocks within a tenant-scoped SQL transaction.
// It retrieves the org_id from the context, binds it locally, and handles commits/rollbacks.
func (tm *TransactionManager) ExecuteInTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	orgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || orgID == "" {
		return status.Errorf(codes.Unauthenticated, "missing tenant context in database transaction")
	}

	tx, err := tm.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to initiate database transaction: %w", err)
	}

	// Recovery safeguard to roll back if a panic occurs in downstream callback logic
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()

	// Bind tenant variable. Scoped locally to this transaction, preventing pool leaks.
	_, err = tx.ExecContext(ctx, "SET LOCAL app.current_org_id = $1", orgID)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("failed to bind database tenant session context: %w", err)
	}

	// Execute transaction queries
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}

	// Commit if execution succeeded
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
```

#### Example Repository Usage
This is how a downstream repository method (e.g., `CreateAccount` in `PostgresAccountRepository`) executes queries within the `TransactionManager` boundary:

```go
func (r *PostgresAccountRepository) CreateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error) {
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, 
			"INSERT INTO accounts (id, org_id, code, name, type, parent_id) VALUES ($1, $2, $3, $4, $5, $6)",
			account.Id, account.OrgId, account.Code, account.Name, account.Type, account.ParentId,
		)
		return err
	})
	if err != nil {
		return nil, err
	}
	return account, nil
}
```

---

## 5. Verification & Testing Seams

Tests are structured into separate verification boundaries to isolate logic and database constraints.

### 5.1 Cryptographic & JWT Unit Tests
Unit tests in [crypto_test.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/domain/crypto_test.go) verify:
- **Hashing Isolation:** Identical passwords hashed consecutively produce distinct, salted outputs.
- **Verification Integrity:** Correct passwords match, while wrong ones return explicit errors.
- **Expiration Enforcement:** Tokens with `exp` timestamps in the past must be rejected.
- **Signature Integrity:** Altering a single character in the JWT payload or signature forces a validation failure.

### 5.2 RLS Isolation Integration Tests
Integration tests for RLS verification ensure database policies cannot be bypassed:

1. **Setup Phase:**
   - Deploy schemas on a test database.
   - Insert records for `Tenant A` and `Tenant B` bypass-style (using a migration connection or superuser).

2. **Read Isolation Verification:**
   - Execute a `SELECT * FROM accounts;` statement.
   - Bound transaction with `SET LOCAL app.current_org_id = 'Tenant-A'`.
   - Assert returned account count is only associated with `Tenant A`.
   - Bound transaction with `SET LOCAL app.current_org_id = 'Tenant-B'`.
   - Assert returned accounts match `Tenant B`.
   - Bound transaction with an empty or unset setting (`""`).
   - Assert zero rows are returned.

3. **Write Isolation Verification:**
   - Bound transaction with `SET LOCAL app.current_org_id = 'Tenant-A'`.
   - Execute an `INSERT` statement targeting a row with `org_id = 'Tenant-B'`.
   - Assert that the database transaction fails with a policy violation error.

### 5.3 Registration & Seeding E2E Flow Test
- Run `AuthService.Register` with a mock organization `Acme Corp`.
- Verify database entries are written for the user, organization, and membership association.
- Intercept the internal downstream gRPC connection to `AccountService` and confirm `SeedDefaultAccounts` succeeds.
- Query the `accounts` table in `account-service` using the newly created `org_id` context.
- Assert that exactly 13 standard IFRS accounts exist and match the static template.
