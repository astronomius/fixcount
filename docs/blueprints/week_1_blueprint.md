# Architectural Blueprint: Week 1 — Repository Scaffolding & Shared Data Contracts

This blueprint provides the exact architectural specification for the Week 1 milestone of the **Self-Accounting Microservices** project. It specifies the monorepo workspace alignment, Protobuf configurations, Go workspace setup, and Next.js frontend framework properties according to **Option B** directory layout.

---

## 1. Project Directory Layout (Option B)

Option B isolates backend gRPC Go services, frontend Next.js modules, and shared Go libraries into structured top-level directories:

```text
. (Workspace Root)
├── go.mod                     # Root Go module for the monorepo
├── go.work                    # Go multi-module workspace definition
├── proto/                     # Protocol Buffer definitions and CLI configs
│   ├── buf.yaml               # Buf linter and format configuration
│   ├── buf.gen.yaml           # Buf Go/gRPC code generation target instructions
│   └── accounting/
│       └── v1/
│           └── core.proto     # Core financial schemas and domain model contracts
├── backend-services/          # Directory containing all backend Go microservices
│   ├── ledger/                # Ledger transaction journaling and balancing service
│   │   ├── go.mod             # Module configuration for ledger service
│   │   └── main.go            # Daemon entrypoint for ledger service
│   ├── account/               # Chart of accounts management service
│   │   ├── go.mod             # Module configuration for account service
│   │   └── main.go            # Daemon entrypoint for account service
│   └── libs/                  # Shared backend Go utilities (e.g., interceptors, validators)
│       └── go.mod             # Module configuration for shared Go libraries
├── frontend/                  # Next.js web application root
│   ├── package.json           # Node project descriptor and dependency listing
│   ├── tsconfig.json          # TypeScript compilation configuration
│   ├── next.config.js         # Next.js compiler settings
│   └── src/
│       └── app/
│           ├── layout.tsx     # Next.js root layout layout structure
│           ├── page.tsx       # Placeholder home screen page element
│           └── globals.css    # Unified visual styling rules (dark-theme design tokens)
└── docs/                      # Project documentation folder
    ├── prds/
    │   └── week_1_prd.md      # Product Requirements Document
    ├── plans/
    │   └── week_1_plan.md     # Phase checklist and strategic roadmap
    └── blueprints/
        └── week_1_blueprint.md # This blueprint specification
```

---

## 2. Protobuf & Code Generation Specifications

### 2.1 Configuration Files

#### buf.yaml
Located at [proto/buf.yaml](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/buf.yaml), this file configures linter rules for the schemas:

```yaml
version: v1
name: buf.build/mydungeon/self-accounting-microservices
lint:
  use:
    - DEFAULT
```

#### buf.gen.yaml
Located at [proto/buf.gen.yaml](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/buf.gen.yaml), this controls Go and gRPC code generation targets:

```yaml
version: v1
plugins:
  - name: go
    out: .
    opt: paths=source_relative
  - name: go-grpc
    out: .
    opt:
      - paths=source_relative
      - require_unimplemented_servers=false
```

### 2.2 Core Schema Definition
Located at [core.proto](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/accounting/v1/core.proto). It enforces monetary safety (no floats) and tenant segregation:

```protobuf
syntax = "proto3";

package accounting.v1;

import "google/protobuf/timestamp.proto";

option go_package = "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1;accountingv1";

// Precise monetary type preventing float issues
message Money {
  int64 amount = 1;      // Smallest unit representation (e.g. 1000 for $10.00 with scale 2)
  string currency = 2;   // ISO 4217 code (e.g., "USD", "EUR")
  int32 scale = 3;       // Decimal places (usually 2, but supports high-precision FX)
}

// Request metadata for tenancy validation
message OrgContext {
  string org_id = 1;
  string user_id = 2;
  string role = 3;
}

// Ledger record for double-entry transactions
message JournalEntry {
  string id = 1;
  string org_id = 2;
  google.protobuf.Timestamp date = 3;
  string memo = 4;
  repeated EntryLine lines = 5;
}

// Single transaction leg
message EntryLine {
  string account_id = 1;
  Money debit = 2;      // Unset/zero if credit
  Money credit = 3;     // Unset/zero if debit
}

// Chart of accounts entry classification
enum AccountType {
  ACCOUNT_TYPE_UNSPECIFIED = 0;
  ACCOUNT_TYPE_ASSET = 1;
  ACCOUNT_TYPE_LIABILITY = 2;
  ACCOUNT_TYPE_EQUITY = 3;
  ACCOUNT_TYPE_REVENUE = 4;
  ACCOUNT_TYPE_EXPENSE = 5;
}

// COA Node representation
message Account {
  string id = 1;
  string org_id = 2;
  string code = 3;        // IFRS-based ledger code (e.g., "1000", "2000")
  string name = 4;
  AccountType type = 5;
  string parent_id = 6;   // Sub-account hierarchy
}
```

---

## 3. Go Multi-Module Workspace Specification

To avoid complex relative file paths (`replace` directives) in development, a Go workspace is maintained at the repository root.

#### go.work
Located at [go.work](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/go.work):

```go
go 1.25.1

use (
	.
	./backend-services/ledger
	./backend-services/account
	./backend-services/libs
)
```

### 3.1 Service Modules Setup

Each microservice is an independent Go module compiling separate binaries but importing shared contracts.

#### backend-services/ledger/go.mod
Located at [ledger/go.mod](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/ledger/go.mod):
```go
module github.com/mydungeon/self-accounting-microservices/backend-services/ledger

go 1.25.1

require (
	github.com/mydungeon/self-accounting-microservices v0.0.0
)
```

#### backend-services/account/go.mod
Located at [account/go.mod](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/account/go.mod):
```go
module github.com/mydungeon/self-accounting-microservices/backend-services/account

go 1.25.1

require (
	github.com/mydungeon/self-accounting-microservices v0.0.0
)
```

#### backend-services/libs/go.mod
Located at [libs/go.mod](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/libs/go.mod):
```go
module github.com/mydungeon/self-accounting-microservices/backend-services/libs

go 1.25.1
```

---

## 4. Next.js Frontend Specification

### 4.1 CLI Setup Parameters
The frontend workspace skeleton is initialized under `/frontend` using the following non-interactive command:
```bash
npx -y create-next-app@latest ./ --ts --app --src-dir --import-alias "@/*" --use-npm --no-tailwind
```

### 4.2 Styling Foundations (Vanilla CSS Design System)
To achieve a premium, high-end financial dashboard visual layout without using bloated libraries, a custom theme setup is defined in [globals.css](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/frontend/src/app/globals.css).

```css
/* Import Modern Display Typography */
@import url('https://fonts.googleapis.com/css2?family=Outfit:wght@300;400;500;600;700&family=Plus+Jakarta+Sans:wght@300;400;500;600;700&display=swap');

:root {
  /* Color Palette (HSL System) */
  --bg-main: 222 47% 7%;          /* Deep Obsidian / Midnight Blue (#0B0F19) */
  --bg-card: 223 37% 11%;         /* Dark Charcoal / Glassmorphic Base (#161D30) */
  --border-muted: 220 20% 20%;    /* Muted Slate borders */
  --text-primary: 210 40% 98%;    /* Ice White */
  --text-muted: 215 15% 65%;      /* Slate Silver */
  
  /* Financial Ledger Indicator Colors */
  --color-debit: 343 90% 60%;     /* Vibrant Rose Red (#F43F5E) */
  --color-credit: 161 84% 43%;    /* Emerald Green (#10B981) */
  --color-accent: 250 89% 66%;    /* Electric Indigo (#6366F1) */
  
  /* Transitions */
  --transition-smooth: 0.3s cubic-bezier(0.4, 0, 0.2, 1);
  --font-display: 'Outfit', sans-serif;
  --font-body: 'Plus Jakarta Sans', sans-serif;
}

body {
  background-color: hsl(var(--bg-main));
  color: hsl(var(--text-primary));
  font-family: var(--font-body);
  margin: 0;
  -webkit-font-smoothing: antialiased;
}

/* Glassmorphism utility for modern premium financial cards */
.premium-card {
  background: linear-gradient(135deg, rgba(22, 29, 48, 0.7) 0%, rgba(22, 29, 48, 0.4) 100%);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border: 1px solid rgba(255, 255, 255, 0.05);
  border-radius: 16px;
  padding: 24px;
  transition: transform var(--transition-smooth), border-color var(--transition-smooth);
}

.premium-card:hover {
  transform: translateY(-4px);
  border-color: rgba(99, 102, 241, 0.3);
}

/* Balance text highlighting for double-entry ledgers */
.amount-debit {
  color: hsl(var(--color-debit));
  font-weight: 600;
}

.amount-credit {
  color: hsl(var(--color-credit));
  font-weight: 600;
}
```

---

## 5. Verification & Testing Seams

The integrity of this architectural structure can be validated programmatically at any time.

| Validation Domain | Verification Command | Criteria |
| :--- | :--- | :--- |
| **API Contract Linter** | `buf lint` | Zero linter warnings; exits with code `0`. |
| **API Contract Formatter** | `buf format --diff` | Output returns empty, confirming styling conformity. |
| **Proto Go Compilation** | `go build ./proto/...` | Builds without errors. |
| **Microservice Scope Compilation** | `go build ./backend-services/...` | Validates standard workspace dependency paths are resolvable. |
| **Frontend Production Build** | `npm run build` (inside `/frontend`) | Ensures Next.js application compiles, compiles TypeScript, and bundles successfully. |
