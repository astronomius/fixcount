# Next-Gen Accounting Microservices Platform

A high-performance, self-hostable, multi-tenant double-entry ledger platform built with Go gRPC microservices, Next.js frontend app router, and DuckDB real-time OLAP reporting databases.

---

## 🏗️ Architecture Overview

The platform uses a modular, domain-per-service architecture with local polyglot storage:

```
┌─────────────────────────────────────────────────────────────┐
│                        CLIENT LAYER                         │
│                  Next.js App (apps/web)                     │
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

### Key Technical Decisions:
* **Monetary Precision**: All monetary values use a custom `Money` message structure wrapping an integer amount (cents/smallest unit) and scaling factor. **Floating-point rounding errors are eliminated.**
* **DuckDB OLAP Aggregations**: Uses DuckDB's native column-store **Appender API** for real-time reporting replication, achieving ingestion rates of **~1.07 million lines/second** and aggregating trial balances in under **4 milliseconds** over 500K lines.
* **Strict Double-Entry Ledger**: The validation engine enforces double-entry balancing rules ($\sum \text{debits} == \sum \text{credits}$), positive values, and matching tenant organization boundaries in a single database transaction.

---

## 📂 Repository Layout

This monorepo layout isolates backend domains, shared logic, schemas, and the frontend web client:

```text
.
├── docker-compose.yml          # Root infrastructure setup (PostgreSQL 16)
├── go.work                     # Go multi-module workspace
├── proto/                      # Shared gRPC Protocol Buffers definitions
│   ├── buf.yaml                # Buf CLI lint configurations
│   ├── buf.gen.yaml            # Buf Go/gRPC code generation parameters
│   └── accounting/v1/          # Financial domain contract files
├── backend-services/           # Backend Go Microservices
│   ├── ledger/                 # Double-entry ledger engine (Postgres persistence)
│   ├── account/                # Chart of accounts service
│   └── libs/                   # Shared libraries (DuckDB benchmark, utilities)
├── frontend/                   # Next.js Web Dashboard
│   ├── src/app/globals.css     # Dark Obsidian theme custom design system
│   └── src/app/page.tsx        # Responsive dashboard layout placeholder
└── scripts/                    # Workspace validation files
```

---

## 🚀 Getting Started

### Prerequisites
* Go `1.25.1` or later
* Node.js `18.x` or later (with `npm`)
* Docker & Docker Compose

### 1. Provision Infrastructure
Start the local PostgreSQL 16 database:
```bash
docker compose up -d
```

### 2. Compile and Verify Backend Codebase
Generate Protobuf Go bindings and verify backend compilation and unit/integration tests:
```bash
# Run Week 1, 2, 3, 4, 5-6, 7, 8 & 9 validation scripts
./scripts/validate_week_1.sh
./scripts/validate_week_2.sh
./scripts/validate_week_3.sh
./scripts/validate_week_4.sh
./scripts/validate_week_5_6.sh
./scripts/validate_week_7.sh
./scripts/validate_week_8.sh
./scripts/validate_week_9.sh
```
*The verification scripts automatically install buf dependencies via BSR/npx, verify code formatting/linting, execute database migrations, and run the backend test suites (validators, ACID transaction boundaries, recursive cycle checks, cryptographic authentication validations, RLS multi-tenant database isolation, synchronous gRPC ledger integrations, DuckDB analytical materialized reports, HTTP REST api-gateway proxies, and compiled Next.js dashboard optimization).*

### 3. Run the Project:

Simply execute this command from the root of the workspace:

```
./scripts/start_dev.sh
```

## 🧪 Testing Seams

The project implements automated verification across three testing seams:
1. **Logic Seam (`go test ./backend-services/ledger/domain/...`)**: Table-driven tests verifying minimum-line constraints, matching tenant contexts, debit/credit matching, and integer overflow checks.
2. **Database Seam (`go test ./backend-services/ledger/db/...`)**: Integration tests validating PostgreSQL ACID rollbacks (rolling back parent entries if line insertions fail).
3. **Performance Seam (`go test ./backend-services/libs/duckdb-benchmark/...`)**: Validates that single-tenant aggregation queries over 500,000 synthetic transaction lines execute in `< 100ms` inside the DuckDB engine.

---

## 🗺️ Roadmap Status

* [x] **Week 1**: Scaffold Option B layout, configure Buf, write shared core Protobuf contracts, and initialize Next.js dashboard visual styles.
* [x] **Week 2**: Build `ledger-service` validation engine, Docker Postgres database migrations, repository transactions, and DuckDB ingestion benchmarks.
* [x] **Week 3**: Implement `account-service` for Chart of Accounts CRUD and seeding default IFRS accounts.
* [x] **Week 4**: Build `auth-service` JWT validation and multi-tenancy row-level security.
* [x] **Week 5-6**: Build `invoice-service` and `expense-service` microservices.
* [x] **Week 7**: Build `reporting-service` (materialized DuckDB read model stream).
* [x] **Week 8**: Build `api-gateway` REST gateway (`grpc-gateway` annotations).
* [x] **Week 9**: Implement dashboard components in the Next.js frontend UI.
* [ ] **Week 10**: End-to-end integration and demonstration environment validation.
