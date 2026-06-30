# Week 1 Plan: Repository Scaffolding & Shared Data Contracts

This plan outlines the strategic checklist, directory scaffolding reconciliation, code generation pipelines, testing seams, and Definition of Done (DoD) for the **Week 1 Milestone** of the **Self-Accounting Microservices** project.

---

## 1. Overview & Strategy

The primary goal of Week 1 is to establish a rock-solid foundation for a multi-tenant, double-entry financial ledger system. This milestone secures:
- A standardized monorepo layout.
- Rigorous linting, formatting, and generation tooling for API/data contracts (`buf`).
- Locked core domain data schemas (`Money`, `OrgContext`, `JournalEntry`, `EntryLine`, `Account`) to prevent float precision rounding errors and set up structural multi-tenancy.
- An empty, compilation-ready frontend structure (Next.js v14+ App Router, TypeScript).

---

## 2. Directory Layout Reconciliation

There is a minor discrepancy between the **PRD Spec** and the **Pre-existing Workspace Directories** already present in the repository. We present two paths forward.

### Option A: Align with Pre-existing Workspace Structure (Recommended)
This approach leverages directories already initialized in the repository (`apps/web`, `libs`, `services`) to minimize structural churn.

```mermaid
graph TD
    root["/ (Root Monorepo)"] --> proto["/proto (Protobuf Contracts)"]
    root --> services["/services (Go Microservices)"]
    root --> libs["/libs (Shared Go Libraries)"]
    root --> apps["/apps/web (Next.js Frontend Workspace)"]
    
    proto --> core_proto["accounting/v1/core.proto"]
    proto --> buf_yaml["buf.yaml (Lint Config)"]
    proto --> buf_gen["buf.gen.yaml (Gen Config)"]
    
    services --> ledger["services/ledger"]
    services --> account["services/account"]
```

### Option B: Align with PRD Layout Specification
This approach restructures the workspace to match the PRD's naming convention exactly.

```mermaid
graph TD
    root["/ (Root Monorepo)"] --> proto["/proto (Protobuf Contracts)"]
    root --> backend["/backend-services (Backend Workspace)"]
    root --> frontend["/frontend (Next.js Frontend Workspace)"]
    
    proto --> core_proto["accounting/v1/core.proto"]
    proto --> buf_yaml["buf.yaml (Lint Config)"]
    proto --> buf_gen["buf.gen.yaml (Gen Config)"]
    
    backend --> ledger["backend-services/ledger"]
    backend --> account["backend-services/account"]
    backend --> libs["backend-services/libs"]
```

> [!NOTE]
> Regardless of the choice, the path mapping in configuration files (like `go.mod`, `go.work`, and frontend configs) must remain consistent. This plan assumes **Option A (Recommended)** as the primary baseline but is easily adapted to Option B.

---

## 3. Step-by-Step Planning Checklist

### Phase 1: Repository Alignment & Directory Setup
- [ ] **Directory Resolution**: Confirm choice between Option A (Pre-existing layout) and Option B (PRD-spec layout).
- [ ] **Backend Services Directory Scaffolding**:
  - [ ] If Option A: Verify `/services` and `/libs` directories exist.
  - [ ] If Option B: Rename `/services` to `/backend-services` and `/libs` to `/backend-services/libs`.
- [ ] **Service Placeholders**:
  - [ ] Initialize placeholder directories for target services: `/services/ledger` (or `/backend-services/ledger`) and `/services/account` (or `/backend-services/account`).
- [ ] **Go Workspace Initialization**:
  - [ ] Create a `go.work` file in the monorepo root to allow seamless cross-service and cross-library dependency resolution without local `replace` directives.
  - [ ] Example `go.work`:
    ```go
    go 1.25.1

    use (
        .
        ./services/ledger
        ./services/account
        ./libs
    )
    ```

### Phase 2: Protobuf Contracts & `buf` CLI Setup
- [ ] **Linter Verification**:
  - [ ] Verify `buf` binary (version `1.32.0` or stable) is installed locally.
  - [ ] Confirm `proto/buf.yaml` is present and targets the `DEFAULT` lint group.
- [ ] **Schema Review**:
  - [ ] Review `proto/accounting/v1/core.proto` to ensure compliance with PRD message and enum structures:
    - [ ] `Money` message (fields: `amount`, `currency`, `scale`).
    - [ ] `OrgContext` message (fields: `org_id`, `user_id`, `role`).
    - [ ] `JournalEntry` message (fields: `id`, `org_id`, `date`, `memo`, `lines`).
    - [ ] `EntryLine` message (fields: `account_id`, `debit`, `credit`).
    - [ ] `AccountType` enum (`ACCOUNT_TYPE_UNSPECIFIED`, `ACCOUNT_TYPE_ASSET`, etc.).
    - [ ] `Account` message (fields: `id`, `org_id`, `code`, `name`, `type`, `parent_id`).
- [ ] **Contract Validation**:
  - [ ] Run `buf lint` within the `proto/` directory to ensure zero style and syntax violations.
  - [ ] Run `buf format --diff` to verify standard protobuf style rules are respected.

### Phase 3: Code Generation Pipeline
- [ ] **Codegen Configuration**:
  - [ ] Review `proto/buf.gen.yaml` to verify the plugins configured:
    - [ ] `go` (configured for `paths=source_relative`).
    - [ ] `go-grpc` (configured for `paths=source_relative`, `require_unimplemented_servers=false`).
- [ ] **Generate Go Code**:
  - [ ] Run `buf generate` in the `proto/` directory.
  - [ ] Verify that `proto/accounting/v1/core.pb.go` and `proto/accounting/v1/core_grpc.pb.go` are generated.
- [ ] **Module Verification**:
  - [ ] Verify the root `go.mod` file contains the correct module prefix: `github.com/mydungeon/self-accounting-microservices`.
  - [ ] Verify that other services in the workspace can successfully import the generated structs using:
    `import accountingv1 "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"`

### Phase 4: Frontend Skeleton Scaffolding
- [ ] **Target Directory Setup**:
  - [ ] If Option A: Set up under `/apps/web` (pre-existing empty folder).
  - [ ] If Option B: Create and set up under `/frontend`.
- [ ] **Next.js Initialization**:
  - [ ] Initialize the Next.js app in the target directory using a non-interactive setup:
    ```bash
    npx -y create-next-app@latest ./ --ts --app --src-dir --import-alias "@/*" --use-npm --no-tailwind
    ```
    *(Note: Use `--tailwind` instead of `--no-tailwind` only if explicitly requested by the user later).*
- [ ] **Aesthetics Foundations**:
  - [ ] Establish a basic styling layout in `src/app/globals.css` using Vanilla CSS. Define core design tokens: HSL color system (sophisticated dark modes, harmonious color schemes), typography (Outfit or Inter font family imports from Google Fonts), and base transitions.
- [ ] **Component Skeleton**:
  - [ ] Add a clean, minimalist homepage placeholder displaying a "Next Gen Accounting Dashboard Skeleton" to verify that the app builds and runs successfully in development mode (`npm run dev`).

### Phase 5: Verification & Testing Seams
- [ ] **Lint and Format Check**:
  - [ ] Setup script/command verification to run:
    - [ ] `buf lint`
    - [ ] `buf format --diff`
- [ ] **Compilation Validation**:
  - [ ] Ensure Go code compiles cleanly without dependencies using:
    `go build ./proto/...`
  - [ ] Run a test build verification of the Next.js app:
    `npm run build` within the frontend/web app directory.

---

## 4. Definition of Done (DoD)

To mark the Week 1 milestone as complete, the following checklist must be fully verified and green:

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **Workspace** | Correct directory layout matches selected option (A or B) and contains placeholder subdirectories | Manual inspection / file listing |
| **Go Setup** | Monorepo root `go.mod` is set up; `go.work` handles multi-directory Go environments | Root-level compilation checks |
| **Protobuf** | `proto/accounting/v1/core.proto` has exact schemas matching the PRD contracts | Code review of the `.proto` file |
| **Linting** | Zero errors returned by contract linters | `buf lint` execution passes with `0` exit code |
| **Formatting** | Code style is unified and adheres to Buf formatting guidelines | `buf format --diff` returns no differences |
| **Codegen** | Go protobuf and gRPC files are generated in the correct locations | `core.pb.go` and `core_grpc.pb.go` exist and are compilation-safe |
| **Frontend** | Next.js skeleton is initialized, uses TypeScript, App Router, and builds cleanly | `npm run build` inside the frontend directory completes successfully |

---

## 5. Out of Scope for Week 1

To maintain strict milestones and prevent scope creep, the following are explicitly deferred:
- Database schema scripts (SQL, migrations), storage repository patterns, or actual database engines.
- REST gateways, OpenAPI compilations, or gRPC-gateway integration.
- Functional UI routes, charts, authentication checks, or page flows in the Next.js client.
- Go business logic, validation rules, balanced-entry math checks, or interceptor token validation (deferred to Week 2).
