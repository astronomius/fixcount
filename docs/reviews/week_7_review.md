# Code Review: Week 7 Next-Gen Accounting Microservices

This document contains the review of Week 7 files for the reporting service, ledger streaming replication, and analytical DuckDB read-model rollup integration.

## Summary

*   **Status**: **FAIL**
*   **Recommendation**: The current implementation contains several **critical security vulnerabilities**, **data replication loss defects**, and **driver-level DuckDB bugs** that will cause immediate crashes in production and cross-tenant data leakage. The release **cannot be approved** in its current state. The most severe issues include complete bypassing of auth-token tenant checks in both Reporting and Ledger services (enabling cross-tenant read/write), silent dropping of real-time replication events under load, blocking of the sync worker's main event-loop, and interleaved Appender calls that violate DuckDB transaction invariants.

---

## Detailed Findings

### 1. MemoryStreamBroker & Replication Thread Safety

> [!CAUTION]
> **Data Replication Loss via Silent Event Drop during Historical Catch-Up**
> *   **Files**: [server.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/server/server.go#L70-L86), [broker.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/server/broker.go#L77-L81)
> *   **Issue**: When a client calls [WatchJournalEntries](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/server/server.go#L61), the service:
>     1. Subscribes to the real-time broker (`s.broker.Subscribe`), which sets up a buffered channel of size 100.
>     2. Reads historical entries from the DB (`s.repo.StreamJournalEntries`) and streams them to the client.
>     During step 2, the subscriber goroutine is occupied reading and sending historical events, and is *not* reading from the real-time subscription channel `sub.Ch`. If there is concurrent write activity exceeding 100 entries while the catch-up query is running, the broker's buffer will fill up. 
>     In `broker.go`, the `Publish` method handles a full channel by silently discarding events:
>     ```go
>     select {
>     case sub.Ch <- entry:
>     default:
>         // Buffer full or slow consumer, drop or skip to avoid blocking the broker
>     }
>     ```
>     Because the subscriber is not yet draining `sub.Ch`, any concurrent write after the 100th buffered event is permanently dropped. The subscriber will finish the catch-up block, read the 100 buffered entries, and remain completely unaware of the dropped events, leading to silent, permanent replication divergence between Postgres and DuckDB.
> *   **Impact**: Permanent read-model data corruption and inaccurate balance reports.
> *   **Resolution**: Implement a non-dropping queue or connection supervisor for subscribers. If dropping is necessary to protect broker memory, the broker must signal an overflow error to the subscriber, prompting it to close the stream and force the sync worker to reconnect and restart catch-up from the last successfully processed checkpoint.

> [!WARNING]
> **Protobuf Pointer Sharing / Data Races Across Subscribers**
> *   **File**: [broker.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/server/broker.go#L70-L84)
> *   **Issue**: The `Publish` method broadcasts the same `*pb.JournalEntry` pointer directly to all matching subscribers. Because protobuf structures in Go are not thread-safe for concurrent read/write operations, if any downstream subscriber goroutine or handler mutates the event (or if the database writer modifies the struct after calling `Publish`), a data race will occur.
> *   **Impact**: Potential memory corruption, panic crashes, or cross-tenant data leakage.
> *   **Resolution**: Clone the journal entry before pushing it to subscriber channels, or ensure it is treated as immutable.
>     ```go
>     import "google.golang.org/protobuf/proto"
>     // Inside Publish loop:
>     clonedEntry := proto.Clone(entry).(*pb.JournalEntry)
>     select {
>     case sub.Ch <- clonedEntry:
>     ...
>     ```

> [!NOTE]
> **Dead / Unused Variable**
> *   **File**: [broker.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/server/broker.go#L42)
> *   **Issue**: The package-level variable `nextSubID` is defined but never used, as the class-bound `b.nextID` is used instead.
> *   **Resolution**: Remove the unused variable statement.

---

## 2. DuckDB Connection Lifecycles & Concurrency

> [!CAUTION]
> **Lack of Connection Limit for In-Memory DuckDB Instance**
> *   **File**: [connection.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/db/connection.go#L11-L23)
> *   **Issue**: When `DUCKDB_PATH` is left empty, DuckDB operates as an in-memory database. In `database/sql`, each connection opened by the pool to `""` actually provisions a *separate, isolated in-memory database*. Under load, Go's connection pool will spin up multiple connections. The `SyncWorker` will write to one database connection, while a gRPC call to `GetTrialBalance` will read from a different connection, returning blank or partial results.
> *   **Impact**: Complete breakdown of in-memory analytical testing and incorrect reports.
> *   **Resolution**: When operating in-memory, restrict the connection pool size to exactly 1 so all goroutines share the same database instance:
>     ```go
>     if dbPath == "" {
>         db.SetMaxOpenConns(1)
>     }
>     ```

---

## 3. DuckDB Appender Batching Errors

> [!CAUTION]
> **Interleaved Appender Writes and Concurrent Connection Use (C-Level Crash)**
> *   **File**: [sync_worker.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/worker/sync_worker.go#L219-L283)
> *   **Issue**: The sync worker starts a transaction `dtx, err := dc.Begin()` and creates two appenders (`entryAppender` and `lineAppender`) on the *same* raw connection. It then interleaves calls to `AppendRow` between both appenders as it loops through entries and their child lines:
>     ```go
>     err = entryAppender.AppendRow(...) // Header
>     for _, line := range entry.Lines {
>         err = lineAppender.AppendRow(...) // Child line
>     }
>     ```
>     In DuckDB, the Appender API takes exclusive control of the connection. You cannot run other queries or have multiple active appenders on the same connection, and you certainly cannot interleave `AppendRow` calls across two appenders. This will immediately cause the DuckDB driver to return errors, fail transaction integrity, or crash the application process via a segmentation fault.
> *   **Impact**: Process crashes and complete failure to ingest batch ledger updates.
> *   **Resolution**: Perform appender operations sequentially rather than interleaved. Write all headers first, close the header appender, and then write all lines:
>     ```go
>     // 1. Append all headers
>     entryAppender, err := duckdb.NewAppenderFromConn(dc, "", "journal_entries")
>     for _, entry := range entries {
>         entryAppender.AppendRow(...)
>     }
>     entryAppender.Close()
> 
>     // 2. Append all lines
>     lineAppender, err := duckdb.NewAppenderFromConn(dc, "", "entry_lines")
>     for _, entry := range entries {
>         for _, line := range entry.Lines {
>             lineAppender.AppendRow(...)
>         }
>     }
>     lineAppender.Close()
>     ```

> [!WARNING]
> **Non-Idempotent Appender Double Close**
> *   **File**: [sync_worker.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/worker/sync_worker.go#L223-L229), [sync_worker.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/worker/sync_worker.go#L285-L290)
> *   **Issue**: The code sets up deferred closures `defer entryAppender.Close()` and `defer lineAppender.Close()`. However, at the end of the success path, it manually calls `entryAppender.Close()` and `lineAppender.Close()` to handle their errors. When the function returns, the deferred calls will execute, invoking `Close()` on the appenders a second time. In `go-duckdb` (depending on the C wrapper version), calling `Close()` on an already destroyed appender risks a segmentation fault or C++ double-free panic.
> *   **Resolution**: Avoid manual double closes. You can use a closure wrapper or assign the error to a named return and handle the close solely within the defer block, or nullify/track the closed state to ensure `Close()` is called exactly once.

---

## 4. Rollup Accuracy & Model Integrity

> [!WARNING]
> **Duplicate Retained Earnings Node Risk**
> *   **File**: [rollup.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/domain/rollup.go#L242-L253)
> *   **Issue**: In `BuildBalanceSheet`, a virtual `retainedEarningsNode` with code `3999` is programmatically created to represent the YTD current period net income and appended to the `equityRoots` array. However, if the Chart of Accounts database already contains an actual retained earnings account (which typically has a code like `3999`), it will be fetched from the database, built by `buildCategoryTree`, and also appended. This results in duplicate Retained Earnings nodes under the Equity section.
> *   **Impact**: Double-counting of current-period net income or conflicting retained earnings ledger balances in the final Balance Sheet report.
> *   **Resolution**: Check if an account with code `3999` already exists in the `equityRoots` tree. If it does, aggregate/merge the YTD net income into its balance instead of appending a duplicate virtual node.

> [!IMPORTANT]
> **Copy-Paste Variable Naming Typo**
> *   **File**: [rollup.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/domain/rollup.go#L298-L305)
> *   **Issue**: In `BuildIncomeStatement`, the virtual root node for Expenses is created but assigned to a variable named `equityRoot`:
>     ```go
>     equityRoot := &TreeNode{
>         ID:       "virtual_expense_root",
>         Code:     "5",
>         Name:     "Expense",
>         Type:     pb.AccountType_ACCOUNT_TYPE_EXPENSE,
>         Children: expenseRoots,
>     }
>     equityRoot.Rollup()
>     ```
>     This is confusing for maintainers reading the code.
> *   **Resolution**: Rename the variable to `expenseRoot`.

> [!NOTE]
> **Unused `asOfDate` Parameter**
> *   **File**: [rollup.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/domain/rollup.go#L188)
> *   **Issue**: The `BuildBalanceSheet` function accepts `asOfDate time.Time` but never uses it.
> *   **Resolution**: Remove it from the signature if redundant, or document its status.

---

## 5. RLS & Tenant Isolation Protection

> [!CAUTION]
> **Critical Security Bypass: Cross-Tenant Data Access (Reporting Service)**
> *   **File**: [handler.go (reporting)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/server/handler.go#L80-L85), [handler.go (reporting)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/server/handler.go#L171-L176), [handler.go (reporting)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/server/handler.go#L263-L268)
> *   **Issue**: The reporting endpoints (`GetTrialBalance`, `GetBalanceSheet`, and `GetIncomeStatement`) extract the `orgID` from the client's request message payload directly (`req.GetContext().GetOrgId()`) and use it in database queries. However, they **completely fail to validate** this ID against the verified tenant ID extracted from the JWT token and stored in the gRPC context (`authinterceptor.OrgIDFromContext(ctx)`).
> *   **Impact**: Mass authorization bypass. Any authenticated user can read the financial sheets of *any other organization* on the system simply by changing the `org_id` value in the gRPC payload.
> *   **Resolution**: Extract the authenticated org ID from the context and ensure it matches the request payload.
>     ```go
>     authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
>     if !ok || authenticatedOrgID == "" {
>         return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
>     }
>     if req.GetContext().GetOrgId() != authenticatedOrgID {
>         return nil, status.Error(codes.PermissionDenied, "unauthorized tenant access")
>     }
>     ```

> [!CAUTION]
> **Critical Security Bypass: Cross-Tenant Write (Ledger Service)**
> *   **File**: [server.go (ledger)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/server/server.go#L39-L49)
> *   **Issue**: Similar to the reporting service, `CreateJournalEntry` trusts the organization context ID supplied in the request body without checking it against the JWT claims stored in the gRPC context:
>     ```go
>     entry.OrgId = req.GetContext().GetOrgId()
>     ```
> *   **Impact**: Any authenticated tenant can write unauthorized double-entry journal entries directly to another tenant's ledger.
> *   **Resolution**: Validate the request's organization ID against the authenticated token org ID extracted from the context.

> [!WARNING]
> **Unauthenticated Streaming Endpoint (`WatchJournalEntries`)**
> *   **File**: [main.go (ledger)](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/main.go#L58-L60)
> *   **Issue**: The ledger service is configured to bypass authorization checks for the `WatchJournalEntries` endpoint because it is invoked by the background sync worker.
> *   **Impact**: Any client on the network can stream the raw ledger log of any organization simply by calling this endpoint with the target org ID, bypassing JWT controls.
> *   **Resolution**: Do not bypass authentication. Instead, secure the endpoint using internal service-to-service authentication (e.g. mutual TLS or a dedicated pre-shared service token passed in gRPC metadata).

---

## 6. Sync Worker Select Blocking Gotcha (Replication Delay / Shutdown Hang)

> [!CAUTION]
> **Blocking Stream Receive within Select Statement**
> *   **File**: [sync_worker.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/reporting/worker/sync_worker.go#L161-L186)
> *   **Issue**: In the sync worker's main consumer loop, a `select` block includes a `default` case that makes a blocking call to `stream.Recv()`:
>     ```go
>     default:
>         res, err := stream.Recv()
>     ```
>     When no replication events are being published by the ledger service, `stream.Recv()` will block execution inside the `default` branch. During this blocking state, the `select` block cannot evaluate the other channels (`ctx.Done()` or `flushTimer.C`).
> *   **Impact**:
>     1. **Infinite Replication Delay on Partial Batches**: If a few events are buffered in `batch` and the stream goes idle, the flush timer will fire but will *never* be handled. The partial batch will sit unflushed in memory until a new event finally arrives to unblock `stream.Recv()`.
>     2. **Shutdown Hang**: When the application receives a shutdown signal (cancelling `ctx`), the worker will hang indefinitely until the stream is closed or a network timeout occurs.
> *   **Resolution**: Do not call `stream.Recv()` in the `default` branch of a select loop. Instead, read from the stream in a helper goroutine and send events (or errors) down a channel, which is then selected upon alongside `ctx.Done()` and `flushTimer.C`.
