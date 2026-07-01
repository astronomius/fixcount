# Code Review: Week 4 Next-Gen Accounting Microservices

This document contains the review of Week 4 files for the identity, authentication service, Row Level Security (RLS) policies, and gRPC interceptors.

## Summary

*   **Status**: **FAIL**
*   **Recommendation**: While the implementation of Row-Level Security (RLS) via [TransactionManager](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/authinterceptor/tx_manager.go#L13) correctly utilizes `SET LOCAL` to prevent connection-pool leaks, and password hashing follows standard practices, there are **critical security vulnerabilities** and **transaction atomicity violations** that require immediate resolution before this release can be approved. Most notably, the [SwitchOrg](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/server/handler.go#L128) endpoint contains a severe privilege escalation vulnerability, user registration suffers from broken distributed transaction atomicity, and the concurrent parent-child cycle insertion race condition from Week 3 remains unresolved.

---

## Detailed Findings

### 1. Cryptographic Safety & JWT Claims Validation

> [!CAUTION]
> **Privilege Escalation and Authorization Bypass in `SwitchOrg`**
> *   **File**: [handler.go (auth)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/server/handler.go#L128-L151)
> *   **Issue**: The [SwitchOrg](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/server/handler.go#L128) endpoint accepts the existing session context inside the request body (`req.Context`) and trusts `req.Context.UserId` directly to verify membership in the target organization:
>     ```go
>     m, err := s.repo.VerifyMembership(ctx, req.Context.UserId, req.TargetOrgId)
>     ```
>     Because the endpoint does not extract the user ID from the verified metadata authorization header (which is processed by the interceptor) and does not validate the signature of `req.Context`, a malicious user can craft a request with *any* user ID. If that targeted user has a membership in the target organization, the service will generate a valid signed JWT for that user, effectively hijacking their session.
> *   **Impact**: Severe session hijacking, privilege escalation, and unauthorized tenant access.
> *   **Resolution**: Do not rely on client-supplied user IDs in the request payload. Instead, extract the user ID from the gRPC context metadata using [UserIDFromContext](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/authinterceptor/interceptor.go#L35):
>     ```go
>     authenticatedUserID, ok := authinterceptor.UserIDFromContext(ctx)
>     if !ok || authenticatedUserID == "" {
>         return nil, status.Error(codes.Unauthenticated, "user is not authenticated")
>     }
>     m, err := s.repo.VerifyMembership(ctx, authenticatedUserID, req.TargetOrgId)
>     ```

> [!WARNING]
> **Missing Custom Claims Presence & Validation**
> *   **Files**: [crypto.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/domain/crypto.go#L85-L103), [handler.go (auth)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/server/handler.go#L153-L174)
> *   **Issue**: [ValidateJWT](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/domain/crypto.go#L85) and the [ValidateToken](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/server/handler.go#L153) endpoint do not verify that the custom claims `user_id` and `org_id` are populated and non-empty. If a token is parsed where `UserID` or `OrgID` is blank (either via signature key leakage or an internal code bug), the token is returned as `Valid: true` with an empty context.
> *   **Impact**: Downstream services relying on the interceptor may receive blank organization contexts, bypassing multi-tenancy constraints.
> *   **Resolution**: Explicitly check that `claims.UserID` and `claims.OrgID` are not empty strings in [ValidateJWT](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/domain/crypto.go#L85):
>     ```go
>     if claims.UserID == "" || claims.OrgID == "" {
>         return nil, ErrInvalidToken
>     }
>     ```

> [!TIP]
> **Hardcoded Fallback JWT Secret**
> *   **File**: [main.go (auth)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/main.go#L41-L44)
> *   **Issue**: The service falls back to a hardcoded default string (`"super-secure-jwt-signing-key-secret-change-me"`) if `JWT_SECRET` is not set in the environment.
> *   **Impact**: High risk of insecure local development defaults leaking into production environments.
> *   **Resolution**: Prevent startup in production environments if `JWT_SECRET` is empty, or enforce a strict configuration check.
>     ```go
>     if jwtSecret == "" {
>         log.Fatalf("CRITICAL: JWT_SECRET environment variable is not configured")
>     }
>     ```

---

### 2. Database Transaction Atomicity & Distributed Failures

> [!CAUTION]
> **Broken Distributed Atomicity in Tenant Registration**
> *   **File**: [handler.go (auth)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/server/handler.go#L51-L77)
> *   **Issue**: The tenant registration handler commits the user, organization, and admin membership to the authentication database inside [RegisterTenant](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/db/repository.go#L107) before calling the downstream `account-service` via [SeedDefaultAccounts](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/server/handler.go#L180). If the downstream gRPC call to seed default accounts fails (due to network timeout, validation, or service unavailability), the registration handler returns an `Internal` server error. However, the user profile is already committed. When the client retries the registration request, it will fail with `AlreadyExists` because the email is taken, leaving the tenant in a half-registered state (user exists, but has no seeded accounts).
> *   **Impact**: Corrupted tenant initialization and inability to recover from downstream seeding failures.
> *   **Resolution**:
>     1.  Decouple seeding from registration by seeding on first login/request if accounts are missing.
>     2.  Or, modify the registration flow to be fully idempotent: if a user registration is retried, allow it to succeed and retry the downstream seeding if the target organization has no accounts.
>     3.  Or, implement a compensating transaction (delete user on downstream failure), though this has its own failure states.

> [!WARNING]
> **Unresolved Concurrent Cycle Insertion Race Condition**
> *   **File**: [handler.go (account)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/server/handler.go#L96-L135)
> *   **Issue**: This issue from Week 3 remains unresolved. During updates, the verification query ([CheckCycle](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/repository.go#L263)) and the database write ([UpdateAccount](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/repository.go#L125)) run in separate transactions. Under concurrent update requests, both operations can validate and check the hierarchy, find no cycles, and subsequently write updates, creating a circular loop.
> *   **Impact**: Database-level hierarchy corruption that will trigger CTE infinite loops (prevented by the depth limit but causing functional errors).
> *   **Resolution**: Enforce validation and updating inside a single atomic database transaction, locking the affected account rows using `SELECT ... FOR UPDATE` before performing cycle checks.

> [!WARNING]
> **Concurrent Seeding Race Condition in `SeedDefaultAccounts`**
> *   **File**: [seeding.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/seeding.go#L59-L94)
> *   **Issue**: `SeedDefaultAccounts` checks `HasAccounts` and calls `SeedAccounts` in separate database transactions. If two requests concurrently trigger seeding for the same tenant, both can see `HasAccounts == false` and attempt to seed the 13 IFRS accounts concurrently, resulting in unique constraint violation errors.
> *   **Impact**: Intermittent internal errors during tenant initialization.
> *   **Resolution**: Use `ON CONFLICT (org_id, code) DO NOTHING` in the seeding SQL script, or perform the check and seeding in a single serializable transaction block.

---

### 3. Row-Level Security (RLS) & Connection Pools

> [!IMPORTANT]
> **Performance Bottleneck in Ledger RLS Policy (`tenant_entry_lines_policy`)**
> *   **File**: [000004_enable_rls.up.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/db/migrations/000004_enable_rls.up.sql#L18-L29)
> *   **Issue**: The `entry_lines` table does not contain a direct `org_id` column. Its RLS policy uses an `EXISTS` subquery to join the parent `journal_entries` table:
>     ```sql
>     USING (EXISTS (
>         SELECT 1 FROM journal_entries
>         WHERE journal_entries.id = entry_lines.journal_entry_id
>           AND journal_entries.org_id = current_setting('app.current_org_id', true)
>     ))
>     ```
>     For large databases, performing an `EXISTS` check on every single line query (even simple selects on `entry_lines`) degrades performance from $O(1)$ to $O(N)$ index/table scans.
> *   **Impact**: Massive latency spike and CPU usage on the database under high load.
> *   **Resolution**: Denormalize `org_id` by adding it directly to the `entry_lines` table. Define a composite foreign key on `(org_id, journal_entry_id)` pointing to `journal_entries(org_id, id)` to enforce relational integrity, and update the RLS policy to a constant-time check:
>     ```sql
>     USING (org_id = current_setting('app.current_org_id', true))
>     ```

> [!NOTE]
> **Correct Row-Level Security Connection Scoping**
> *   **File**: [tx_manager.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/authinterceptor/tx_manager.go#L43-L48)
> *   **Verification**: The [TransactionManager](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/authinterceptor/tx_manager.go#L13) correctly uses `SET LOCAL app.current_org_id = $1`. Using `SET LOCAL` restricts the parameter scope to the active transaction. When the connection is returned to Go's connection pool, the setting is discarded by PostgreSQL. This effectively mitigates the risk of cross-tenant data leakage via pool pollution.

---

### 4. General Architecture & Configuration

> [!TIP]
> **Missing Auth Interceptor Registration on Auth Service**
> *   **File**: [main.go (auth)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/auth/main.go#L72-L73)
> *   **Issue**: While `account-service` correctly configures the [AuthInterceptor](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/authinterceptor/interceptor.go#L46), the `auth-service` itself does not register any unary or stream interceptor in `main.go`. This means that `SwitchOrg` and `ValidateToken` are run without interceptor protection.
> *   **Resolution**: Standardize interceptor configuration across all gRPC services. Register the interceptor on the auth server with bypasses set for public endpoints like `Register` and `Login`.
