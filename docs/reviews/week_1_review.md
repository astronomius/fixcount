# Code Review: Week 1 Next-Gen Accounting Microservices

This document contains the review of Week 1 files for the multi-tenant double-entry ledger system.

## Summary

*   **Status**: **PASS WITH CONDITIONS**
*   **Recommendation**: The code compiles and builds cleanly without errors. The aesthetic and visual layout of the frontend is premium and conforms to styling guidelines. However, there are architectural gaps (lack of gRPC service contracts) and domain logic errors in the bookkeeping UI visualization of Debits and Credits.

---

## Detailed Findings

### 1. gRPC Boundaries & API Contracts
> [!IMPORTANT]
> **No gRPC Services Defined**
> *   **File**: [core.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/core.proto)
> *   **Issue**: The proto contract defines only the data structures (`Money`, `OrgContext`, `JournalEntry`, `EntryLine`, `AccountType`, `Account`). It does not define any `service` or RPC endpoints (e.g., `LedgerService`, `AccountService`).
> *   **Impact**: While the backend stubs import the compiled protobuf definitions, they do not implement any server or client interfaces because no service contract is established.
> *   **Resolution**: Define standard gRPC service interfaces in `core.proto` or separate service proto files for the `Account` and `Ledger` service boundaries.

### 2. Correctness & Bookkeeping Domain Logic
> [!WARNING]
> **Debit and Credit Visualization Error**
> *   **Files**: [page.tsx](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/frontend/src/app/page.tsx#L67-L101), [globals.css](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/frontend/src/app/globals.css#L12-L15)
> *   **Issue**: In double-entry bookkeeping, Debits and Credits do not map statically to simple positive (`+` / green) and negative (`-` / red) values:
>     *   For **Asset Accounts** (e.g., `1000 - Cash & Equivalents`), a **Debit** increases the asset balance. In the UI, the `$15,000.00` increase is tagged with the class `amount-credit` (Emerald Green).
>     *   For **Liability Accounts** (e.g., `2000 - Accounts Payable`), a **Credit** increases the liability balance. In the UI, the liability increase/decrease is styled with `amount-debit` (Vibrant Rose Red).
>     *   An offsetting transaction (Cash increase offset by Accounts Payable increase) must consist of a **Debit to Cash** and a **Credit to Accounts Payable**.
> *   **Impact**: Mapping Debits statically to Red/Negative and Credits statically to Green/Positive is contrary to double-entry accounting standards and will lead to user confusion in a professional financial system.
> *   **Resolution**: Align the UI semantics and CSS classes with true double-entry rules. Avoid static color-coding of debit/credit unless based on the specific `AccountType` context.

### 3. Maintainability & Code Quality
> [!NOTE]
> **Heavy Inline Styling in JSX**
> *   **File**: [page.tsx](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/frontend/src/app/page.tsx)
> *   **Issue**: The frontend code relies heavily on inline `style={{ ... }}` attributes for font configurations, margins, displays, and borders.
> *   **Impact**: This makes it difficult to maintain design consistency, reuse layouts, or adapt the dashboard to responsive breakpoint changes.
> *   **Resolution**: Move inline styles to CSS modules or class utilities in `globals.css` to leverage the layout structure cleanly.

### 4. Project Structuring (Go Workspaces)
> [!TIP]
> **Workspace and Dependency Management**
> *   **Files**: [go.work](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/go.work), [go.mod](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/go.mod)
> *   **Status**: **Excellent**
> *   **Observations**: The Go workspace correctly groups the root, backend-services modules (`ledger`, `account`, `libs`), allowing seamless local development. Go version `1.25.1` is consistently used throughout all files.

---

## Conclusion & Action Plan

1.  **gRPC Definition**: Add service definitions to `proto` contracts to establish clear microservice interfaces.
2.  **Domain Correctness**: Refactor the frontend visualization to correctly present Debits and Credits based on the account type (Asset, Liability, Equity, Revenue, Expense).
3.  **UI Cleanup**: Migrate inline CSS styles in `page.tsx` into unified CSS classes in `globals.css`.
