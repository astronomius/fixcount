# Week 9 Plan: Frontend Dashboard Integration (Next.js & REST Client)

This plan outlines the strategic checklist, directory structure, page routes, state management, UI component specifications, and Definition of Done (DoD) for the **Week 9 Milestone** of the **Next-Gen Accounting Platform**.

---

## 1. Overview & Strategy

The primary goal of Week 9 is to connect the Next.js frontend application with the backend APIs via the `api-gateway` REST bridge. We will build a premium financial interface with clean dark mode aesthetics, responsive tabular layouts, dynamic tree hierarchies, and real-time reports query capabilities.

Key execution goals:
1. **Token Integration**: Securely save registration/login JWTs and apply authorization headers to client calls.
2. **State & Form Handling**: Manage line-item rows inside creation wizards and compute totals reactively.
3. **Tree Rollup Visualization**: Translate flat account lists into folder-based tree layouts.
4. **DuckDB Report Rendering**: Display Trial Balance, Balance Sheet, and Income Statement reports with correct mathematical signs.

---

## 2. Directory & Route Layout

We will add the pages and API clients directly into the existing `frontend/` workspace:

```text
frontend/
├── lib/
│   └── api.ts                              # HTTP Client with JWT interceptor and API route mappings
├── pages/ or app/ (depending on layout)
│   ├── login.tsx                           # Login authentication view
│   ├── register.tsx                        # Tenant registration & seed initiator
│   └── dashboard/
│       ├── index.tsx                       # Dashboard Overview
│       ├── accounts.tsx                    # Chart of Accounts nested tree view & CRUD modals
│       ├── invoices.tsx                    # Invoices ledger list and line-item creation wizard
│       ├── bills.tsx                       # Expense bills ledger list and line-item creation wizard
│       └── reports.tsx                     # Live financial reports dashboard (DuckDB statements viewer)
```

---

## 3. Step-by-Step Planning Checklist

### Phase 1: API Integration Layer

- [ ] **Create HTTP Client `lib/api.ts`**:
  - [ ] Implement `apiRequest` helper using `fetch` or `axios`.
  - [ ] Intercept outgoing calls to set `Authorization: Bearer <token>` from `localStorage`.
  - [ ] Map API routes to matching `api-gateway` REST endpoints:
    - [ ] `auth`: `/api/v1/auth/login`, `/api/v1/auth/register`, `/api/v1/auth/switch-org`.
    - [ ] `accounts`: `/api/v1/accounts` (GET/POST/PUT/DELETE), `/api/v1/accounts/seed` (POST).
    - [ ] `invoices`: `/api/v1/invoices` (GET/POST/PUT), `/api/v1/invoices/{id}/pay` (POST).
    - [ ] `bills`: `/api/v1/bills` (GET/POST/PUT), `/api/v1/bills/{id}/pay` (POST).
    - [ ] `reports`: `/api/v1/reports/trial-balance`, `/api/v1/reports/balance-sheet`, `/api/v1/reports/income-statement`.

### Phase 2: Authentication Views

- [ ] **Build Login Page (`login.tsx`)**:
  - [ ] Email and password form.
  - [ ] Save JWT on success, redirect to dashboard.
- [ ] **Build Register Page (`register.tsx`)**:
  - [ ] Email, password, and organization name form.
  - [ ] On successful registration:
    - [ ] Save JWT.
    - [ ] Call `POST /api/v1/accounts/seed` to seed default IFRS accounts.
    - [ ] Redirect to dashboard.

### Phase 3: Chart of Accounts (COA) Tree Page (`accounts.tsx`)

- [ ] **Fetch and Parse Accounts**:
  - [ ] Query `GET /api/v1/accounts`.
  - [ ] Write a helper function in TypeScript to recursively parse flat account array into nested parent-child trees using `parent_id` matching.
- [ ] **Tree Rendering Component**:
  - [ ] Render nested collapsible list items.
  - [ ] Add visual icons for account categories (Asset, Liability, Equity, Revenue, Expense).
- [ ] **CRUD Operations Modals**:
  - [ ] Modal for **Create Account**: inputs code, name, type, and parent account ID.
  - [ ] Modal for **Delete Account**: calls delete endpoint.

### Phase 4: Invoice & Expense Bill Ledgers (`invoices.tsx`, `bills.tsx`)

- [ ] **Grid/Table Listings**:
  - [ ] Render header list (ID, Customer/Vendor, Status, Amount, Due Date).
  - [ ] Render Status Badges cleanly (Draft, Issued/Open, Paid, Void).
- [ ] **Creation Wizards**:
  - [ ] Modal or form displaying metadata inputs (Customer/Vendor ID, Dates).
  - [ ] Line-items grid: dynamic addition/removal of lines (description, account, quantity, unit price).
  - [ ] Auto-calculate row amount (quantity * unit price) and document sum.
- [ ] **Payment execution modal**:
  - [ ] Input cash account (defaulting to cash account `1000`), payment amount, and date.
  - [ ] Trigger payment REST endpoints.

### Phase 5: Financial Statement Reports Screen (`reports.tsx`)

- [ ] **Reports Tabs Layout**:
  - [ ] Render three main sections: **Trial Balance**, **Balance Sheet**, **Income Statement**.
- [ ] **Balance Sheet view**:
  - [ ] Recursively print Asset, Liability, and Equity root categories with rolled-up nested sub-balances.
  - [ ] Render bottom check line: Assets vs Liabilities + Equity. Highlight balanced status.
- [ ] **Income Statement view**:
  - [ ] Display Revenue and Expense category lists, and compute Net Income.

---

## 4. Definition of Done (DoD)

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **Auth Flow** | Standard registration, login, token store, and seed execution | Register seeds default accounts and opens dashboard |
| **Header Security** | Requests forward the JWT token in authorization metadata | Inspect network request headers in browser tools |
| **COA Tree** | Flat accounts array is successfully nested and tree renders collapsible nodes | Verify nested tree rendering on accounts screen |
| **Invoice CRUD** | Invoices are created with multiple line items, totals calculated, and payments execute | Create invoice, verify REST POST call payload, trigger pay, and verify status changes to Paid |
| **Reports View** | Reports display aggregated hierarchies directly from the gateway | Load balance sheet and verify assets/liabilities matching |
| **Build & Run** | Next.js app compiles and starts dev server | `npm run build` exits with 0 |

---

## 5. Out of Scope

- Detailed multi-user permission roles (Admin, Editor, Read-Only) interface controls.
- Graph visualizers (pie charts, line graphs) - focusing strictly on standard accounting report sheets.
