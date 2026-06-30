# PRD: Week 1 — Repository Scaffolding & Shared Data Contracts

## Problem Statement

The problem that the user is facing, from the user's perspective.

As a solo developer starting a complex Go gRPC microservices-based accounting system, I need a robust, linted, and scalable project repository structure and standard data model contracts (Protobuf definitions) from day one. Without these, the project will quickly devolve into spaghetti directories, incompatible service interfaces, and monetary precision issues.

## Solution

The solution to the problem, from the user's perspective.

Initialize a Go-based monorepo workspace containing:
1. A structured backend layout under `/backend-services` and a frontend layout under `/frontend`.
2. A Protobuf definition directory (`/proto`) managed by the `buf` CLI for linting, formatting, and automatic gRPC code generation.
3. Locked core financial data contracts defined in Protobuf messages (`Money`, `OrgContext`, `JournalEntry`, `EntryLine`, `Account`), preventing float precision errors and setting up multi-tenant metadata schemas.

## User Stories

A LONG, numbered list of user stories. Each user story should be in the format of:

1. As an <actor>, I want a <feature>, so that <benefit>

1. As an accounting system developer, I want a standardized monorepo directory layout, so that I can scale backend gRPC services, client-side web apps, and common code libraries independently yet cohesively.
2. As a developer, I want my Protobuf files linted and formatted via the `buf` CLI, so that all developers write clean, consistent API contracts without styling debates.
3. As a financial system developer, I want a `Money` Protobuf message structure containing an integer amount, currency string, and fractional scale, so that we prevent float rounding issues across all ledger transactions.
4. As a security architect, I want an `OrgContext` message containing user, role, and organization identifiers, so that gRPC interceptors can consistently enforce multi-tenant data isolation and row-level security.
5. As an accountant, I want a `JournalEntry` structure that records balanced debits and credits, so that the ledger engine can consistently process valid double-entry transactions.
6. As a business administrator, I want an `Account` message to represent the Chart of Accounts hierarchy, so that transactions can be categorized into assets, liabilities, equity, revenue, and expenses.
7. As a frontend engineer, I want a placeholder Next.js app directory structure in the monorepo, so that I can begin building the client dashboard in subsequent sprints.

## Implementation Decisions

A list of implementation decisions that were made. This can include:
- The modules that will be built/modified
- The interfaces of those modules that will be modified
- Technical clarifications from the developer
- Architectural decisions
- Schema changes
- API contracts
- Specific interactions

### Project Monorepo Structure
We will adopt a monorepo structure separating frontend, services, and shared libraries:
- `/proto`: Protobuf schema files (`*.proto`), `buf.yaml` (lint rules), and `buf.gen.yaml` (code generation config).
- `/backend-services`: Standalone subdirectories for backend Go services (e.g., `/backend-services/ledger`, `/backend-services/account`).
- `/frontend`: Next.js web application skeleton (Next.js v14+ App Router, TypeScript).
- `/backend-services/libs`: Shared internal Go libraries (such as gRPC interceptors or validation helpers).

### Protobuf CLI Tooling
- We will use `buf` version `1.32.0` (or latest stable) for managing Protocol Buffers.
- Pre-commit or local validation will run `buf lint` and `buf format`.

### Shared Data Contracts (`proto/accounting/v1/core.proto`)
The primary schemas defining core domain types must match the prototype details below:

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

## Testing Decisions

A list of testing decisions that were made. Include:
- A description of what makes a good test (only test external behavior, not implementation details)
- Which modules will be tested
- Prior art for the tests (i.e. similar types of tests in the codebase)

### Seam Testing Approach
1. **Contract Validation (Linter Seam)**:
   - Command: `buf lint`
   - Expected Behavior: Ensure zero style violations, correct directory layout, and complete enum mapping.
2. **Schema Formatting Seam**:
   - Command: `buf format --diff`
   - Expected Behavior: Ensure schemas conform exactly to protobuf style standards.
3. **Workspace Check**:
   - Verify `go.mod` is set up at the root or per-service to handle generated code imports.

## Out of Scope

A description of the things that are out of scope for this PRD.

- Implementing the Go microservice codebases or database engines (SQL schemas, repository patterns).
- Exposing REST gateways (`api-gateway`) or compiling actual OpenAPI specs.
- Writing Next.js functional routing or pages.

## Further Notes

Any further notes about the feature.

- The `go_package` prefix in protobuf files assumes the repository destination module: `github.com/mydungeon/self-accounting-microservices`.
- In Week 2, the ledger service will compile and implement validation logic based on these models.
