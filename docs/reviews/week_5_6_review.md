# Code Review: Week 5-6 Next-Gen Accounting Microservices

This document contains the review of Week 5-6 files for the **Invoice Service** and **Expense Service**, including proto definitions, database migrations, validators, repositories, ledger client wrappers, gRPC handlers, and server entry points.

## Summary

*   **Status**: **FAIL**
*   **Recommendation**: The services implement standard business flows for invoices and expenses and follow the ledger integration patterns. However, they contain **severe security flaws** (complete multi-tenancy bypass), **distributed transaction atomicity issues** (gRPC calls inside database transactions), and **critical concurrency race conditions** (payment/update races) that require immediate resolution before approval.

---

## Detailed Findings

### 1. Cryptographic Safety & Multi-Tenant Isolation

> [!CAUTION]
> **Complete Multi-Tenancy Bypass / Authorization Overwrite**
> *   **Files**: 
>     *   [invoice/server/handler.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/invoice/server/handler.go#L40)
>     *   [expense/server/handler.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/expense/server/handler.go#L40)
> *   **Issue**: The server uses a gRPC interceptor that validates the client's JWT and injects the authenticated `OrgContext` into the Go context. However, inside every single request handler (e.g., `CreateInvoice`, `GetInvoice`, `UpdateInvoice`, `PayInvoice`, `ListInvoices` and their expense counterparts), the code overrides the authenticated context with the unvalidated client-supplied request context:
>     ```go
>     ctx = authinterceptor.ContextWithOrgContext(ctx, req.GetContext())
>     ```
>     Because the handler trusts the unvalidated `req.GetContext()` and overwrites the context keys, an attacker authenticated in **Tenant A** can send a request with a valid Tenant A JWT, but place **Tenant B's** ID in `req.Context.OrgId`. The handler will overwrite the tenant context, and the database queries/writes will execute as Tenant B.
> *   **Impact**: Absolute cross-tenant data leakage, unauthorized write access, and full compromise of tenant isolation boundaries.
> *   **Resolution**: Compare the authenticated tenant ID from the context (validated by the interceptor) with the client's requested `OrgId` to ensure they match, or simply ignore client-supplied context and extract tenant details only from the validated context:
>     ```go
>     authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
>     if !ok || authenticatedOrgID == "" {
>         return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
>     }
>     // Enforce or overwrite the payload's org context with the authenticated one
>     ```

> [!WARNING]
> **Unsafe Context Fallback in Repositories**
> *   **Files**:
>     *   [invoice/db/repository.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/invoice/db/repository.go#L106-L111)
>     *   [expense/db/repository.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/expense/db/repository.go#L106-L111)
> *   **Issue**: Inside `CreateInvoiceWithTx` and `CreateBillWithTx`, if the repository cannot extract `org_id` from the context, it falls back to using the client-provided value from the model structure:
>     ```go
>     orgID, ok := authinterceptor.OrgIDFromContext(ctx)
>     if !ok || orgID == "" {
>         orgID = inv.OrgId
>     }
>     ```
>     This is a failure-open approach. The repository should fail explicitly if the authenticated tenant context is missing.
> *   **Impact**: Risk of executing queries without proper tenant restriction in edge cases or if interceptors are misconfigured.
> *   **Resolution**: Return an error if `orgID` is not present in the context.

---

### 2. Database Row-Level Security (RLS)

> [!IMPORTANT]
> **Performance Bottleneck in Child Table RLS Policies**
> *   **Files**:
>     *   [000001_create_invoice_schema.up.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/invoice/db/migrations/000001_create_invoice_schema.up.sql#L68-L92)
>     *   [000001_create_expense_schema.up.sql](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/expense/db/migrations/000001_create_expense_schema.up.sql#L68-L92)
> *   **Issue**: The child tables (`invoice_lines`, `invoice_payments`, `bill_lines`, `bill_payments`) do not contain a direct `org_id` column. Their RLS policies use an `EXISTS` subquery to join with the parent table (`invoices` or `bills`) to verify the tenant ownership:
>     ```sql
>     USING (EXISTS (
>         SELECT 1 FROM invoices 
>         WHERE invoices.id = invoice_lines.invoice_id
>           AND invoices.org_id = current_setting('app.current_org_id', true)
>     ))
>     ```
>     This causes a performance bottleneck because every select, update, or delete on the child tables requires a join to check access permissions. For large tables, queries degrade from $O(1)$ to $O(N)$ index scans.
> *   **Impact**: Severe database latency spikes and CPU exhaustion under high volume.
> *   **Resolution**: Denormalize `org_id` directly into all child tables. Add a composite foreign key on `(org_id, parent_id)` referencing the parent table `(org_id, id)`, and update the policies to use a constant-time check:
>     ```sql
>     USING (org_id = current_setting('app.current_org_id', true))
>     ```

---

### 3. Distributed Transaction Atomicity & Concurrency

> [!CAUTION]
> **Synchronous gRPC Calls Inside Database Transaction Blocks**
> *   **Files**:
>     *   [invoice/server/handler.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/invoice/server/handler.go#L47-L62)
>     *   [expense/server/handler.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/expense/server/handler.go#L47-L62)
> *   **Issue**: In handlers for creation, updates, and payments, the service calls `ledgerPoster` (which executes synchronous gRPC calls to the downstream `ledger-service`) inside the database transaction:
>     ```go
>     err := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
>         ...
>         _, err = s.ledgerPoster.PostInvoiceIssuance(ctx, createdInvoice)
>         if err != nil { ... }
>     })
>     ```
>     If the downstream gRPC call succeeds, but the database write fails or the transaction commit fails afterward, the local transaction rolls back, but the journal entry remains committed in the ledger service.
> *   **Impact**:
>     1.  **Distributed inconsistent state** (orphaned journal entries in the ledger service with no matching invoice/payment record).
>     2.  **Connection pool exhaustion** because database connections are held open during external network I/O.
> *   **Resolution**: Decouple the ledger posting from the database transaction. Use the Transactional Outbox pattern: write an outbox record locally within the database transaction, and publish to the ledger asynchronously using an outbox worker.

> [!WARNING]
> **Concurrency Race Conditions on Payments (Overpayment Vulnerability)**
> *   **Files**:
>     *   [invoice/server/handler.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/invoice/server/handler.go#L144-L185)
>     *   [expense/server/handler.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/expense/server/handler.go#L144-L185)
> *   **Issue**: In `PayInvoice` and `PayBill`, the handler reads the current unpaid balance and runs validation logic *outside* the SQL transaction block. Two concurrent payment requests on the same document will both see the same unpaid balance, pass the check, and concurrently record payments.
> *   **Impact**: Multiple payment records can be recorded that exceed the remaining unpaid balance, allowing invoices or bills to be overpaid, violating business validation logic.
> *   **Resolution**: Run the read queries (`GetInvoice` and `GetUnpaidBalance`) inside the database transaction, and lock the document row using `SELECT ... FOR UPDATE` to serialize concurrent payment operations.

---

### 4. General Architecture & Efficiency

> [!IMPORTANT]
> **$N+1$ Database Queries on List Endpoints**
> *   **Files**:
>     *   [invoice/db/repository.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/invoice/db/repository.go#L331-L337)
>     *   [expense/db/repository.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/expense/db/repository.go#L331-L337)
> *   **Issue**: `ListInvoices` and `ListBills` fetch all matching IDs in a single query, then loop over the IDs to call `GetInvoiceWithTx`/`GetBillWithTx` which performs additional queries to retrieve the header and lines.
> *   **Impact**: If a tenant has 100 invoices, listing them executes 201 distinct SQL queries. This leads to massive performance degradation.
> *   **Resolution**: Implement bulk retrieval by querying all headers and all matching lines in single batch queries using SQL joins or `IN` clauses.

> [!NOTE]
> **Double-Entry Balance Rules Validation**
> *   **Files**:
>     *   [invoice/server/ledger_client.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/invoice/server/ledger_client.go)
>     *   [expense/server/ledger_client.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/expense/server/ledger_client.go)
> *   **Verification**: The ledger mappings are correct and follow standard double-entry principles (Assets increase by Debit, decrease by Credit; Liabilities/Revenue increase by Credit, decrease by Debit). All journal entries are balanced (total debits equal total credits) and currencies/scales match.

> [!TIP]
> **Floating-Point Precision Vulnerability in Validator**
> *   **Files**:
>     *   [invoice/domain/validator.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/invoice/domain/validator.go#L71)
>     *   [expense/domain/validator.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/expense/domain/validator.go#L71)
> *   **Issue**: The line amount check is computed as:
>     ```go
>     expectedLineAmount := int64(line.Quantity * float64(line.UnitPrice.Amount))
>     ```
>     Casting directly to `int64` truncates the decimal part. Floating-point precision issues (IEEE-754 representation, e.g., `0.1 * 10 = 0.9999999999999999`) will cause the calculation to truncate down (e.g., to `0` instead of `1`), producing mathematical mismatch errors on legitimate client values.
> *   **Resolution**: Use rounding when converting float calculations back to integers:
>     ```go
>     expectedLineAmount := int64(math.Round(line.Quantity * float64(line.UnitPrice.Amount)))
>     ```
