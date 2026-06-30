# Next-Gen Accounting Platform

> **How Might We** build a real-time, self-hostable accounting system for SMBs outgrowing QuickBooks — using Go gRPC microservices that are modular, performant, and open to extension?

---

## Problem Statement

SMBs that outgrow QuickBooks face a painful choice: pay enterprise prices for Sage/NetSuite, or stay stuck in a tool that batches data, locks them in, and can't be extended. There is no high-quality, open-source, self-hostable alternative with a modern service architecture. This system fills that gap.

---

## Recommended Direction

Build a **modular Go gRPC accounting platform** with a clean domain-per-service boundary, a REST/JSON API Gateway for external consumers, and polyglot persistence matched to each domain's needs.

The core differentiators:
- **Real-time ledger** — no batch processing; every transaction is immediately reflected in reports
- **Self-hosted via Docker Compose** — businesses own their data, no vendor lock-in; `docker compose up` works in under 10 minutes with seed data
- **IFRS-first** — default chart of accounts and reporting follow IFRS; accounting standard stored as a per-org config flag
- **Open extension model** — well-defined proto contracts; hybrid approach: core data types locked upfront, RPC methods evolve with code
- **Next.js web app** in `apps/web/` as a REST API consumer (same repo, separate folder); API-first with OpenAPI docs from buf

The AI layer ships as **rule-based categorization with user feedback loop** (keyword/regex rules, user corrections become new org-scoped rules). If build runs over schedule, AI service slips to v1.1 — manual categorization is acceptable at launch.

---

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        CLIENT LAYER                         │
│              Web App / External API Consumers               │
└──────────────────────────┬──────────────────────────────────┘
                           │ HTTP/REST + JSON
┌──────────────────────────▼──────────────────────────────────┐
│                      API GATEWAY                            │
│           grpc-gateway → REST/JSON facade                   │
└──┬──────────┬──────────┬──────────┬──────────┬─────────────┘
   │ gRPC     │ gRPC     │ gRPC     │ gRPC     │ gRPC
   ▼          ▼          ▼          ▼          ▼
┌──────┐ ┌────────┐ ┌─────────┐ ┌─────────┐ ┌──────────┐
│ledger│ │account │ │ invoice │ │ expense │ │reporting │
│svc   │ │svc     │ │ svc     │ │ svc     │ │ svc      │
│      │ │        │ │         │ │         │ │          │
│  PG  │ │  PG    │ │   PG    │ │   PG    │ │  DuckDB  │
└──────┘ └────────┘ └─────────┘ └─────────┘ └──────────┘

┌──────────┐  ┌──────────┐
│ auth-svc │  │  ai-svc  │
│ PG+Redis │  │    PG    │
└──────────┘  └──────────┘
```

---

## Service Breakdown

| Service | Responsibility | Storage |
|---|---|---|
| `ledger-service` | Double-entry journal engine — every financial event as debit/credit entries | PostgreSQL |
| `account-service` | Chart of accounts (Assets, Liabilities, Equity, Revenue, Expenses) | PostgreSQL |
| `invoice-service` | Invoicing, line items, payment status, Accounts Receivable | PostgreSQL |
| `expense-service` | Expense recording, categorization, Accounts Payable | PostgreSQL |
| `reporting-service` | P&L, Balance Sheet — real-time OLAP aggregations | DuckDB |
| `auth-service` | User management, JWT auth, RBAC, multi-tenancy isolation | PostgreSQL + Redis |
| `ai-service` | Rule-based transaction categorization (ML-ready schema) | PostgreSQL |
| `api-gateway` | gRPC-gateway, REST/JSON facade, request routing | Stateless |

---

## Tech Stack

| Layer | Technology |
|---|---|
| Language | Go 1.22+ |
| RPC Framework | gRPC + Protocol Buffers |
| Proto Management | `buf` CLI (lint, generate, breaking change detection) |
| API Gateway | `grpc-gateway` (generates REST from proto annotations) |
| Primary DB | PostgreSQL 16 (ACID, row-level security for multi-tenancy) |
| Analytics DB | DuckDB (embedded OLAP — P&L/Balance Sheet aggregations) |
| Cache / Sessions | Redis 7 |
| Auth | JWT + refresh tokens |
| Containerization | Docker + Docker Compose (local-first) |
| Testing | Go `testing` + `testcontainers-go` for integration tests |
| Observability | `slog` structured logging (OpenTelemetry-ready schema) |

---

## MVP Scope

**In — what ships in v1.0:**
- [ ] Double-entry ledger with journal entry validation
- [ ] Chart of accounts CRUD with hierarchical structure
- [ ] Invoice creation, line items, status tracking (Draft → Sent → Paid)
- [ ] Expense recording with category assignment
- [ ] P&L Statement and Balance Sheet (real-time via DuckDB)
- [ ] Multi-tenant auth with org isolation (row-level security)
- [ ] REST API Gateway over all services
- [ ] Rule-based transaction auto-categorization
- [ ] Docker Compose local development environment
- [ ] Proto contracts with `buf` linting enforced in CI

**Definition of Done for MVP:**
> A user can sign up, create their chart of accounts, record income and expenses, and see an accurate real-time P&L — all via REST API, running locally in Docker Compose.

---

## Not Doing (and Why)

| Feature | Reason |
|---|---|
| **Payroll** | Regulatory complexity per jurisdiction; a separate product domain |
| **Inventory / COGS** | Supply-chain accounting is a different problem space entirely |
| **Tax Reporting** | Jurisdiction-specific, changes constantly, carries legal liability |
| **Bank Feed Sync (Plaid)** | Expensive API + compliance overhead; add in v1.1 after users exist |
| **Audit Trail** | Important but not blocking v1.0; add in v1.1 with event log table |
| **Multi-currency / FX** | Scope creep for MVP; design schema to support it later |
| **ML Auto-categorization** | No training data on day one; rule-based is good enough to start |
| **Kafka / Event Streaming** | Operational overhead for a solo dev; synchronous gRPC calls for MVP |
| **Kubernetes** | Docker Compose locally first; k8s is a deployment concern, not an MVP concern |
| **Revenue Recognition (ASC 606)** | Enterprise-only complexity, overkill for SMB target |

---

## Key Assumptions — Resolved ✅

| Assumption | Decision | Rationale |
|---|---|---|
| **Deployment model** | Self-hosted via Docker Compose (primary) | "Own your data" is the core value prop; `docker compose up` UX must work in <10 min |
| **Accounting standard** | IFRS as default | Used in 140+ countries; per-org config flag; GAAP preset available |
| **UI surface** | Next.js in `apps/web/` + OpenAPI docs | Same repo, separate folder; web app is a pure REST consumer |
| **Reporting data flow** | Dedicated read model: ledger → DuckDB via gRPC stream | Clean service isolation; `WatchJournalEntries` stream → DuckDB upsert; Kafka-ready |
| **Auth / multi-tenancy** | Single JWT with `org_id` claim; switch-org issues new JWT | Stripe/Linear pattern; every service extracts `org_id` via shared interceptor + PG row-level security |
| **DuckDB scaling** | Benchmark in Week 2 before building reporting-service | 500K synthetic journal entries → P&L query; pivot to PG materialized views if >100ms |
| **Proto contracts** | Core types locked upfront; RPC methods evolve | `Money`, `OrgContext`, `JournalEntry`, `EntryLine`, `Account` defined before any Go code |
| **AI categorization** | Rule-based + user feedback loop | Keyword/regex rules; user corrections become org-scoped rules; fully explainable; no model server |
| **Scope safety valve** | AI service slips to v1.1 if needed | Core accounting engine is complete without AI; manual categorization is acceptable at launch |

---

## Open Questions — Resolved ✅

All open questions closed during /grill-me session (2026-06-30). See **Key Assumptions — Resolved** table above.

### Remaining Pre-Build Decisions
- [ ] Which IFRS account code standard to use for default chart of accounts seed data? (e.g., generic IFRS codes or a regional adaptation)
- [ ] What's the `docker compose up` seed org experience? (demo org pre-populated with sample data, or blank slate?)
- [ ] OpenAPI spec generation: use `protoc-gen-openapiv2` or a separate `swaggo/swag` pass on the gateway?

---

## Build Order (Revised)

```
Week 1:    Repo scaffold + buf setup + shared proto types (Money, OrgContext, JournalEntry, Account)
Week 2:    ledger-service (double-entry engine, exhaustive tests) + DuckDB benchmark spike
Week 3:    account-service + IFRS chart of accounts seed data
Week 4:    auth-service + JWT middleware + Postgres row-level security (multi-tenancy)
Week 5-6:  invoice-service + expense-service
Week 7:    reporting-service (DuckDB read model, gRPC WatchJournalEntries sync, P&L + Balance Sheet)
Week 8:    api-gateway (grpc-gateway + OpenAPI docs) + Docker Compose full assembly
Week 9:    apps/web (Next.js dashboard — P&L view, invoice list, expense list)
Week 10:   Integration testing + end-to-end scenario validation + demo org seed data

[v1.1]     ai-service (rule-based categorization + feedback loop)
[v1.1]     Audit trail (immutable event log table in ledger-service)
[v1.1]     Multi-currency / FX support
[v1.1]     Bank feed sync (Plaid/TrueLayer)
```

---

*Generated: 2026-06-30 | Status: Pre-build ideation | Next step: Validate assumptions with target users*
