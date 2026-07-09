# PRD: Week 9 — Frontend Dashboard Integration (Next.js & REST Client)

## Problem Statement

To make the Next-Gen Accounting Platform fully operational for end-users, we need an interactive, visually stunning frontend dashboard. Currently, all backend services and the API Gateway are fully operational, but they can only be called via curl/gRPC clients. We need to construct the Next.js user interface to consume the gateway's HTTP REST endpoints, enabling user registration, JWT session management, Chart of Accounts tree navigation, invoice/bill CRUD, payments execution, and real-time DuckDB financial reporting.

## Solution

Implement the frontend dashboard inside the existing `frontend/` directory using Next.js, React, and Vanilla CSS/TailwindCSS (based on current setup). The frontend will:
1. Establish JWT token storage (localStorage/session-scoped cookies) and authorization headers injection.
2. Build responsive, premium views with sleek animations and dark mode styling:
   - **Auth Screen**: Login, Register, and Organization Seeding.
   - **Chart of Accounts (COA) Tree View**: Dynamic hierarchy rendering, CRUD modals, and cycle-check warning handlers.
   - **Invoices & Bills Ledger**: Grid/list tables, creation wizards, line-items inputs, and single-click payment status transitions.
   - **Financial Reports Viewer**: Clean, formatted Balance Sheet, Income Statement, and Trial Balance queries, demonstrating natural accounting signs.

---

## User Stories

1. As a new user, I want to register an account and seed default IFRS accounts in a single click, so that I can start recording transactions immediately.
2. As a accountant, I want to view my organization's Chart of Accounts in a nested tree layout, so that I can easily understand the account hierarchy.
3. As a billing manager, I want to create an invoice with multiple line items and execute payments against it, so that revenue is accurately posted.
4. As an executive, I want to load the Balance Sheet and Income Statement reports instantly (resolving in under 100ms), so that I can check the financial status of my company in real-time.

---

## Detailed Feature Specifications

### 1. HTTP Client & Auth Integration
- Create an API client module (e.g., `frontend/lib/api.ts`) wrapping standard `fetch` calls.
- Include a request interceptor that automatically reads the active token from `localStorage` and appends the `Authorization: Bearer <JWT>` header to all outgoing requests.
- Handle `401 Unauthorized` responses by automatically redirecting the user to the Login screen.

### 2. Authentication Views
- **Login Page**: Fields for email and password. Redirects to Dashboard on success.
- **Registration Page**: Fields for email, password, and Organization Name. On registration success, it triggers the default accounts seeding endpoint (`POST /api/v1/accounts/seed`) before routing to the dashboard.

### 3. Chart of Accounts Tree Interface
- Query `GET /api/v1/accounts` and construct a nested JSON tree in the browser based on parent/child relationships (`parent_id` matching).
- Render interactive folder/file list items showing the account code, name, and type.
- Modals for **Create Account** and **Edit Account** allowing field updates.

### 4. Invoices & Bills Management
- **Lists View**: Display headers (ID, Customer/Vendor ID, Amount, Status, Due Date). Group status badges cleanly (e.g., green for Paid, yellow for Issued/Open, grey for Draft).
- **Invoice/Bill Creator**: Dynamic form where users can append multiple line items (description, quantity, unit price). Calculates total amounts client-side prior to submission.
- **Pay Modal**: Prompts for payment amount, payment date, and cash account code (defaulting to cash account `1000`). Triggers payment endpoint upon submission.

### 5. Financial Reports Screen
- Display three report tabs: **Trial Balance**, **Balance Sheet**, and **Income Statement**.
- Render the reports in a professional grid schema with columns for Account Code, Account Name, and Debit/Credit or Balance.
- Render the Balance Sheet check: assert `Assets = Liabilities + Equity` and highlight net assets.

---

## Technical Design & Aesthetics

1. **Colors**: Premium dark theme using rich dark slate backgrounds (`#0f172a`), deep border separators, and vibrant accents (emerald for assets/revenue, indigo for active states, crimson for expenses).
2. **Micro-animations**: Smooth hover transitions on buttons and table rows. Pulse loaders during reports calculation fetch.
3. **Typography**: Set Outfit or Inter font pairings for maximum legibility of financial tables.

---

## Testing Decisions

### Seam Testing Approach
1. **Component Tests**:
   - Verify the tree-rendering helper correctly builds nested hierarchies from flat arrays.
   - Verify the invoice builder computes line-item math totals correctly.
2. **Integration Checks**:
   - Stub the API Gateway endpoints and verify that the client correctly appends the `Authorization` header on all HTTP requests.
