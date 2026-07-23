# Next-Gen ERP (Finance, Accounting, Inventory) Microservices Platform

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
├── Dockerfile                  # Multi-target builder compiling all microservices
├── docker-compose.yml          # Multi-service compose orchestrating Postgres + all 7 services
├── go.work                     # Go multi-module workspace
├── proto/                      # Shared gRPC Protocol Buffers definitions
│   ├── buf.yaml                # Buf CLI lint configurations
│   ├── buf.gen.yaml            # Buf Go/gRPC code generation parameters
│   └── accounting/v1/          # Financial domain contract files
├── backend-services/           # Backend Go Microservices
│   ├── auth/                   # BCrypt password hashing & JWT tenant generation
│   ├── account/                # Chart of accounts service
│   ├── ledger/                 # Double-entry ledger engine (Postgres persistence)
│   ├── invoice/                # Customer invoice service
│   ├── expense/                # Vendor bill service
│   ├── reporting/              # DuckDB materialized read model stream & tree rollups
│   ├── api-gateway/            # grpc-gateway proxy translating REST/JSON requests
│   └── libs/                   # Shared libraries (authinterceptor, benchmarks)
├── frontend/                   # Next.js Web Dashboard
│   ├── src/app/globals.css     # Dark Obsidian theme custom design system
│   └── src/app/page.tsx        # Responsive dashboard layout placeholder
└── scripts/                    # Workspace validation files
    ├── seed_demo.go            # Programmatic E2E multi-tenant transactions seeder
    └── validate_week_10.sh     # Comprehensive E2E system health check runner
```

---

## 🚀 Getting Started

### Prerequisites
* Go `1.25.1` or later
* Node.js `18.x` or later (with `npm`)
* Docker & Docker Compose

### 1. Build and Start the Entire Platform in Docker
To launch the database and all 7 backend services concurrently inside a secure container network with hot-reloading (via Air) and the Next.js frontend:
```bash
# Compile dev containers and launch Go services and Next.js frontend
./scripts/start_dev.sh
```
*Note: The PostgreSQL database container automatically mounts and executes `scripts/init.sql` on startup, running all required schemas and multi-tenant RLS policies. The script mounts the workspace directory into the containers to allow Air to watch for Go source changes and hot-reload them dynamically.*

### 2. Run the E2E Multi-Tenant Seeder Program
To programmatically register tenants, seed Charts of Accounts, record transactions, and run report calculations and security boundary checks:
```bash
go run scripts/seed_demo.go
```

### 3. Interactive API Exploration (Swagger UI)
Once the platform is running, open your web browser and navigate to:
* **Interactive Swagger UI**: [http://localhost:8080/swagger/](http://localhost:8080/swagger/)
* **Raw Swagger OpenAPI JSON Schema**: [http://localhost:8080/swagger.json](http://localhost:8080/swagger.json)

---

## 🧪 Testing & Verification

### Run API Endpoint Integration Tests
We provide E2E integration test scripts to verify REST API endpoints for the main domain services:
```bash
# Test all Account Service REST endpoints
./scripts/test_account_endpoints.sh

# Test all Invoice Service REST endpoints
./scripts/test_invoice_endpoints.sh

# Test all Ledger Service REST endpoints (including SSE watch streaming)
./scripts/test_ledger_endpoints.sh
```

### Run the Weekly Verification Suites
Each week has a dedicated verification shell script that executes formatting, linting, migration tests, and unit/integration test seams:
```bash
# Run validation scripts
./scripts/validate_week_1.sh
./scripts/validate_week_2.sh
./scripts/validate_week_3.sh
./scripts/validate_week_4.sh
./scripts/validate_week_5_6.sh
./scripts/validate_week_7.sh
./scripts/validate_week_8.sh
./scripts/validate_week_9.sh
./scripts/validate_week_10.sh
```

---

## 🗺️ Roadmap Status

* [x] **Week 1**: Scaffold Option B layout, configure Buf, write shared core Protobuf contracts, and initialize Next.js dashboard visual styles.
* [x] **Week 2**: Build `ledger-service` validation engine, Docker Postgres database migrations, repository transactions, and DuckDB ingestion benchmarks.
* [x] **Week 3**: Implement `account-service` Chart of Accounts CRUD and seed default IFRS accounts.
* [x] **Week 4**: Build `auth-service` JWT validation and multi-tenancy row-level security (RLS).
* [x] **Week 5-6**: Build `invoice-service` and `expense-service` microservices.
* [x] **Week 7**: Build `reporting-service` (materialized DuckDB read model stream).
* [x] **Week 8**: Build `api-gateway` REST gateway (`grpc-gateway` annotations).
* [x] **Week 9**: Implement dashboard components in the Next.js frontend UI.
* [x] **Week 10**: End-to-end integration and demonstration environment validation.

## Next Plan
- Inventory Modules
- OCR
- Agentic and AI Chat Features
- Asset Storage for Evidence (Documents)
- Print, Export, Import