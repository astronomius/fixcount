# Week 10 Plan: End-to-End Integration & Demo Validation

This plan outlines the strategic checklist, Swagger UI integration, E2E seeder program specs, E2E validation script steps, and Definition of Done (DoD) for the **Week 10 Milestone** of the **Next-Gen Accounting Platform**.

---

## 1. Overview & Strategy

The main goal of Week 10 is to run E2E validation of the entire system. This ensures that:
- Microservices interact with each other seamlessly.
- RLS boundaries are secure across the entire API Gateway surface.
- DuckDB's background stream-syncing and rollups are fully accurate under sequential transactions.
- A visual API documentation page is available via Swagger UI.

---

## 2. Planning Checklist

### Phase 1: Swagger UI Integration
- [ ] **Configure Swagger HTML serving**:
  - [ ] Add a handler in `backend-services/api-gateway/main.go` to serve a simple Swagger UI HTML page at `/swagger/` pointing to the `/swagger.json` spec.
  - [ ] Use a Swagger UI CDN wrapper inside the HTML to avoid bundling large static assets in the Go binary.

### Phase 2: E2E Seeder Script (`scripts/seed_demo.go`)
- [ ] **Setup E2E REST queries**:
  - [ ] Implement client-side calls for registration, seeding, invoice creation, bill recording, payments execution, and report fetching.
- [ ] **Simulate Tenant Alpha**:
  - [ ] Register `alpha@company.com` for "Alpha Corp".
  - [ ] Fetch auth token.
  - [ ] Issue invoice for `$10,000`.
  - [ ] Pay `$6,000` against the invoice.
  - [ ] Issue bill for `$3,000`.
  - [ ] Pay `$3,000` against the bill.
- [ ] **Simulate Tenant Beta**:
  - [ ] Register `beta@company.com` for "Beta Inc".
  - [ ] Fetch auth token.
  - [ ] Issue invoice for `$20,000`.
  - [ ] Pay `$20,000` against the invoice.
- [ ] **Run Assertions**:
  - [ ] Assert Alpha's Trial Balance total debit = total credit = `$16,000`.
  - [ ] Assert Alpha's Balance Sheet shows Cash = `$3,000`, Net Assets = `$7,000`.
  - [ ] Assert Alpha's Income Statement shows Revenue = `$10,000`, Expense = `$3,000`, Net Income = `$7,000`.
  - [ ] Assert Beta's Trial Balance total debit = total credit = `$40,000`.
  - [ ] Assert querying Alpha's endpoints with Beta's JWT fails with `403 Forbidden` (or returns zero tenant info), proving RLS boundary security.

### Phase 3: E2E Automation Script (`scripts/validate_week_10.sh`)
- [ ] **Setup E2E Script**:
  - [ ] Launch Postgres docker containers.
  - [ ] Boot all 7 services in the background (Auth, Ledger, Account, Invoice, Expense, Reporting, API Gateway).
  - [ ] Wait for port `8080` (API Gateway) to respond to health probes.
  - [ ] Run `go run scripts/seed_demo.go`.
  - [ ] Output verification results.
  - [ ] Clean up background services and process PIDs on script exit.

---

## 3. Definition of Done (DoD)

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **API Docs** | Swagger UI serves visual API contracts at `/swagger/` | Querying `/swagger/` returns valid Swagger UI page |
| **E2E Seeding** | Go script executes multi-tenant registrations and seeds document lines | Script logs show successful HTTP calls to gateway |
| **Calculations** | Trial balance, balance sheet, and income statement compute correct double-entries | Seader asserts Alpha's Net Income = `$7,000`, Cash = `$3,000`, Debits = Credits = `$16,000` |
| **RLS Isolation** | Tenant B's JWT cannot access Tenant A's financial statements | Seader asserts that cross-tenant report requests return `403 Forbidden` |
| **Automation** | E2E script runs compilation, seeding, verification, and cleanup in a single pass | `./scripts/validate_week_10.sh` exits with code 0 |
