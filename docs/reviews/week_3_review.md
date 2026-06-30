# Code Review: Week 3 Next-Gen Accounting Microservices

This document contains the review of Week 3 files for the multi-tenant Chart of Accounts (COA) management and bootstrapping service.

## Summary

*   **Status**: **PASS WITH CONDITIONS**
*   **Recommendation**: The Chart of Accounts service implementation is highly structured, using clean interfaces, domain-level validation, and recursive CTE cycle detection. It integrates well with the generated gRPC contracts and supports idempotent database seeding. However, there are critical vulnerabilities around **infinite loops in recursive CTE cycle detection**, **concurrent cycle insertion race conditions (lack of write transactions/locking)**, **missing hierarchical account type validations**, **insufficient validation of empty organization contexts**, and **leaked database details/mismapped gRPC status codes** that must be resolved prior to production release.

---

## Detailed Findings

### 1. Correctness, Tree Integrity & Cycle Detection

> [!CAUTION]
> **Infinite Loop Vulnerability in Recursive CTE Query (`CheckCycle`)**
> *   **File**: [repository.go:L199-L229](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/repository.go#L199-L229)
> *   **Issue**: The recursive CTE query for parent-child cycle detection traverses the ancestry chain without a recursion depth ceiling or a cycle termination clause. If a parent-child cycle is ever introduced (either via concurrent update races or direct database modifications), any call to `CheckCycle` for the affected nodes will trigger an infinite recursion loop in PostgreSQL.
> *   **Impact**: Database CPU exhaustion, connection pool saturation, and complete Denial of Service (DoS) of the accounts microservice.
> *   **Resolution**: Implement a safety depth limit (e.g., maximum depth of 100) or use PostgreSQL's `CYCLE` clause (PG 14+). Adding a depth ceiling is highly recommended for backward compatibility:
>     ```sql
>     WITH RECURSIVE ancestors AS (
>         SELECT id, parent_id, org_id, 1 AS depth
>         FROM accounts
>         WHERE id = $1
>         
>         UNION ALL
>         
>         SELECT a.id, a.parent_id, a.org_id, an.depth + 1
>         FROM accounts a
>         INNER JOIN ancestors an ON a.id = an.parent_id
>         WHERE an.depth < 100 -- Prevents infinite loops
>     )
>     SELECT EXISTS (
>         SELECT 1 
>         FROM ancestors 
>         WHERE id = $2
>     ) AS is_circular;
>     ```

> [!WARNING]
> **Concurrent Cycle Insertion Race Condition**
> *   **File**: [handler.go:L70-L91](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/server/handler.go#L70-L91), [validator.go:L152-L160](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/validator.go#L152-L160)
> *   **Issue**: During account updates, the cycle-detection query (`CheckCycle`) and the database write (`UpdateAccount`) are executed as completely separate, non-transactional database operations on different connection pool sessions. Under concurrent updates (e.g., Request 1 tries to set A's parent to B, while Request 2 concurrently tries to set B's parent to A), both validations can concurrently check the database, find no cycle, and then execute updates.
> *   **Impact**: Successful insertion of a parent-child cycle (`A <-> B`) into the database, bypassing Go-side domain checks. This subsequent cycle will trigger the CTE infinite loop described above.
> *   **Resolution**: Bundle validation and update operations into a single serializable/locking database transaction, utilizing `SELECT ... FOR UPDATE` (locking nodes in a deterministic order to prevent deadlocks) or advisory locks during update path changes.

> [!WARNING]
> **Missing Hierarchical Account Type Consistency Check**
> *   **Files**: [validator.go:L46-L93](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/validator.go#L46-L93), [validator.go:L96-L163](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/validator.go#L96-L163)
> *   **Issue**: There is no validation enforcing that a sub-account (child) has the same `AccountType` as its parent account. A tenant could create an `Asset` account whose parent is a `Liability` or `Expense` account, which violates basic Accounting Principles and leads to corrupted Chart of Accounts hierarchies.
> *   **Impact**: Structural reporting errors and logic bugs in downstream trial balance and ledger systems.
> *   **Resolution**: In both `ValidateCreate` and `ValidateUpdate`, check that the child type matches the parent type when a parent is assigned:
>     ```go
>     if parent.Type != account.Type {
>         return errors.New("account validation failed: sub-account type must match parent account type")
>     }
>     ```

> [!IMPORTANT]
> **No Check for Changing Parent Account Type with Active Children**
> *   **File**: [validator.go:L96-L163](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/validator.go#L96-L163)
> *   **Issue**: When updating an account's details (`ValidateUpdate`), there is no check preventing a user from changing the `type` of a parent account that already has children. If account A (parent, type `Asset`) has child B (type `Asset`), a user can update A's type to `Liability`. This leaves child B with a mismatching parent type, bypassing type consistency.
> *   **Impact**: Corrupts structural integrity of the hierarchy.
> *   **Resolution**: Disallow changing the `type` of an account during updates if the account already has active children:
>     ```go
>     hasChildren, err := v.repo.HasChildren(ctx, updated.OrgId, updated.Id)
>     if err != nil {
>         return err
>     }
>     if hasChildren && updated.Type != existing.Type {
>         return errors.New("account validation failed: cannot change account type when sub-accounts exist")
>     }
>     ```

---

### 2. Multi-Tenancy & Database Constraints

> [!IMPORTANT]
> **Missing Database-Level Tenant Enforcements on Parent-Child Links**
> *   **File**: [000001_create_accounts.up.sql:L14-L17](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/migrations/000001_create_accounts.up.sql#L14-L17)
> *   **Issue**: The foreign key `fk_accounts_parent` references only `accounts(id)`. At the database level, there is nothing preventing an account in Tenant A from referencing an account in Tenant B as its parent. While Go-side validation checks this, it violates the "defense-in-depth" multi-tenancy principle.
> *   **Impact**: Potential cross-tenant data leaks if database validation is bypassed.
> *   **Resolution**: Define a composite unique constraint/index on `(org_id, id)` and reference it in the parent-child foreign key:
>     ```sql
>     CONSTRAINT uq_accounts_org_id UNIQUE (org_id, id),
>     CONSTRAINT fk_accounts_parent FOREIGN KEY (org_id, parent_id) 
>         REFERENCES accounts(org_id, id) 
>         ON DELETE RESTRICT
>     ```

> [!WARNING]
> **No Validation for Empty Tenant ID (`OrgId`)**
> *   **File**: [validator.go:L51-L53](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/validator.go#L51-L53)
> *   **Issue**: `ValidateCreate` and `ValidateUpdate` verify that `orgCtx.OrgId == account.OrgId`, but do not verify that the value itself is non-empty. If a request is received with an empty/blank `org_id`, the service will write the account to the database with `org_id = ""`. Because `org_id` is defined as `NOT NULL` but not `CHECK (org_id <> '')`, this succeeds.
> *   **Impact**: Potential bypass of tenant isolation boundaries and database pollution.
> *   **Resolution**: Add an explicit check in `validator.go`:
>     ```go
>     if orgCtx.OrgId == "" {
>         return errors.New("validation failed: organization ID is required")
>     }
>     ```

> [!TIP]
> **Redundant Index on Code Column**
> *   **File**: [000001_create_accounts.up.sql:L28-L29](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/migrations/000001_create_accounts.up.sql#L28-L29)
> *   **Issue**: The migration creates `idx_accounts_code` on the `code` column. However, a unique constraint `uq_accounts_org_code UNIQUE (org_id, code)` is already declared, which automatically creates a composite unique index on `(org_id, code)`. Since all lookups filter by `org_id`, a standalone index on `code` is redundant.
> *   **Impact**: Redundant storage usage and extra write latency during insertions.
> *   **Resolution**: Drop `idx_accounts_code` from the migrations since the composite unique index covers tenant-specific code lookups.

---

### 3. Transaction Atomicity & Correctness

> [!IMPORTANT]
> **Unchecked Rows Affected on Updates and Deletions**
> *   **Files**: [repository.go:L104-L116](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/repository.go#L104-L116), [repository.go:L119-L123](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/db/repository.go#L119-L123)
> *   **Issue**: In `UpdateAccount` and `DeleteAccount`, the repository executes `UPDATE` and `DELETE` SQL commands but does not verify `RowsAffected()`. If a row matching the `id` and `org_id` does not exist (or has been concurrently deleted), the database will report success (0 rows changed) and the repository returns `nil` error.
> *   **Impact**: False positive responses where clients are told an account was updated/deleted successfully, but the change never occurred.
> *   **Resolution**: Check `res.RowsAffected()` and return `sql.ErrNoRows` if the count is zero:
>     ```go
>     res, err := r.db.ExecContext(ctx, query, ...)
>     if err != nil {
>         return nil, err
>     }
>     rows, err := res.RowsAffected()
>     if err != nil {
>         return nil, err
>     }
>     if rows == 0 {
>         return nil, sql.ErrNoRows
>     }
>     ```

> [!WARNING]
> **Race Condition in Idempotent Default Account Seeding**
> *   **File**: [seeding.go:L58-L94](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/domain/seeding.go#L58-L94)
> *   **Issue**: The `SeedDefaultAccounts` method checks `HasAccounts` outside the write transaction. Under concurrent bootstrapping requests for a new tenant, both threads can see `HasAccounts == false` and attempt to seed the 13 IFRS accounts concurrently. The second thread will fail with unique constraint violations.
> *   **Impact**: Internal service errors during tenant registration bootstrap.
> *   **Resolution**: Implement the `HasAccounts` check inside the `SeedAccounts` transaction context (or use `ON CONFLICT DO NOTHING`), returning a structured "already seeded" response rather than throwing a unique key violation.

---

### 4. Error Handling & API Safety

> [!IMPORTANT]
> **Database Error Leakage and Mismapped gRPC Status Codes**
> *   **File**: [handler.go:L52-L63](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/server/handler.go#L52-L63), [handler.go:L94-L113](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/server/handler.go#L94-L113)
> *   **Issue**: The gRPC handler methods convert all database errors to `NotFound` or `InvalidArgument`. For example, if a client requests an account using an invalid UUID string, Postgres will throw a type error, which the handler translates to a `NotFound` containing the raw SQL error string. If the DB is down or times out, it's also mapped to `NotFound` or `InvalidArgument` instead of `Internal`/`Unavailable`.
> *   **Impact**: Leakage of internal database schema details to clients, and incorrect status codes that break retry policies.
> *   **Resolution**: Map errors using structured helpers:
>     ```go
>     if err == sql.ErrNoRows {
>         return nil, status.Error(codes.NotFound, "account not found")
>     }
>     // Log internal database errors and return codes.Internal without leaking raw details
>     log.Printf("database error: %v", err)
>     return nil, status.Error(codes.Internal, "internal server error")
>     ```

> [!TIP]
> **Lack of Database Connection Pool Configuration**
> *   **File**: [main.go:L24-L32](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/main.go#L24-L32)
> *   **Issue**: Go's default `sql.Open` leaves the connection pool settings unconfigured (MaxIdleConns defaults to 2, MaxOpenConns defaults to unlimited). Under heavy load, this causes high connection churn (repeatedly opening and closing TCP connections) or risks exhausting PostgreSQL file descriptors.
> *   **Resolution**: Configure sensible production connection pool settings:
>     ```go
>     dbConn.SetMaxOpenConns(25)
>     dbConn.SetMaxIdleConns(25)
>     dbConn.SetConnMaxLifetime(5 * time.Minute)
>     ```
