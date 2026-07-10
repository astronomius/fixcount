# PRD: Week 10 — End-to-End Integration & Demo Validation

## Problem Statement

Now that all backend microservices, the API gateway proxy, and the Next.js frontend application have been built, we need a unified verification process. This includes validating that data flows correctly across the entire double-entry architecture (Auth ➔ Accounts ➔ Invoices/Bills ➔ Ledger ➔ Sync Worker ➔ DuckDB OLAP ➔ Reporting APIs ➔ Gateway ➔ UI) and verifying that Row-Level Security (RLS) isolation remains airtight under realistic multi-tenant transaction volumes. We also need a repeatable demonstration environment that seeds realistic transactional data to showcase the platform's capabilities.

## Solution

Create a comprehensive end-to-end (E2E) integration suite and demonstration bootstrap system. This will include:
1. **API Gateway Swagger Viewer**: Integrate a lightweight, self-hosted Swagger UI page inside the `api-gateway` serving path (at `/swagger/`) to allow users to interact with API contracts directly.
2. **Automated E2E Seeder (`scripts/seed_demo.go`)**: Write a Go script that programmatically registers two distinct tenant organizations, seeds standard accounts, issues invoices and expense bills, records document payments, and asserts that DuckDB reports (Balance Sheets, Income Statements) yield correct balanced aggregates for each tenant without data leakage.
3. **E2E Validation Seam (`scripts/validate_week_10.sh`)**: An automated script that orchestrates the local dev environment, triggers the seeder, executes tests, asserts results, and cleans up containers.

---

## User Stories

1. As a developer, I want to execute a single command to spin up all microservices and seed realistic data, so that I can inspect the application's behavior.
2. As a security auditor, I want to run a verification script that registers separate tenants and asserts that Tenant A cannot query or read any transactions belonging to Tenant B, ensuring RLS policies remain functional.
3. As a developer integrating external clients, I want to access a self-hosted Swagger UI dashboard to quickly inspect paths, schemas, and test endpoints.

---

## Detailed Feature Specifications

### 1. Self-Hosted Swagger UI
- Add static Swagger UI assets to the `api-gateway` or load them via CDN in a simple HTML handler.
- Serve this handler at `/swagger/` on port `8080`, pointing to the merged `/swagger.json` endpoint.

### 2. E2E Seeder Script (`scripts/seed_demo.go`)
- Create a Go file that executes standard REST calls against the API Gateway on `http://localhost:8080`:
  - **Tenant A Registration**: `POST /api/v1/auth/register` (e.g., `alpha@company.com`, Org: `Alpha Holdings`).
  - **Tenant B Registration**: `POST /api/v1/auth/register` (e.g., `beta@company.com`, Org: `Beta Logistics`).
  - Verify default IFRS accounts are seeded automatically for both.
  - **Tenant A Transactions**:
    - Issue invoice for `$10,000` (Debit: Accounts Receivable, Credit: Revenue).
    - Record payment of `$6,000` against the invoice (Debit: Cash, Credit: Accounts Receivable).
    - Record expense bill for `$3,000` (Debit: Expense, Credit: Accounts Payable).
    - Pay bill of `$3,000` (Debit: Accounts Payable, Credit: Cash).
  - **Tenant B Transactions**:
    - Issue invoice for `$20,000`.
    - Record payment of `$20,000`.
  - **Assertions Check**:
    - Query reports for Tenant A (using Alpha's JWT). Assert Trial Balance Debits = Credits = `$16,000`.
    - Assert Tenant A reports show Net Income of `$7,000` (`$10,000` Revenue - `$3,000` Expense), and Cash balance of `$3,000` (`$6,000` collection - `$3,000` payment).
    - Query Tenant A reports with Tenant B's JWT. Assert that the request fails or yields zero records (proving multi-tenant boundary compliance).

---

## Verification & Testing Decisions

- The automated validation script `scripts/validate_week_10.sh` will:
  1. Boot up the local Postgres database container.
  2. Launch all 7 backend microservices (Auth, Ledger, Account, Invoice, Expense, Reporting, API Gateway) concurrently.
  3. Wait for all services to become healthy.
  4. Run `go run scripts/seed_demo.go` to execute the transactions seeder and run API assertions.
  5. Shut down all services and print verification status.
