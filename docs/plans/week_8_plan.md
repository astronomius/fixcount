# Week 8 Plan: API Gateway (REST/HTTP Bridge via grpc-gateway)

This plan outlines the strategic checklist, directory structure, routing options, middleware requirements, Swagger/OpenAPI setup, testing boundaries, and Definition of Done (DoD) for the **Week 8 Milestone** of the **Self-Accounting Microservices** project.

---

## 1. Overview & Strategy

The primary goal of the Week 8 milestone is to establish the `api-gateway` microservice. This gateway will run as a reverse proxy, translating standard REST/JSON HTTP requests from browser-based frontend applications into gRPC calls that target the backend services.

Key elements of this phase include:
1. **Annotating Protobuf schemas**: Modify all existing proto definitions to specify REST paths, request bodies, and method types.
2. **Custom Metadata Matcher**: Forward incoming HTTP `Authorization` headers to outgoing gRPC calls to propagate tenant JWTs.
3. **CORS Preflight Interceptor**: Allow access from `http://localhost:3000` and respond to browser preflight `OPTIONS` handshakes immediately.
4. **OpenAPI Swagger output**: Automatically generate and serve OpenAPI 2.0 schema files.

---

## 2. Directory & Workspace Layout

The `api-gateway` service will be added to the monorepo as a new microservice module:

```mermaid
graph TD
    root["/ (Root Monorepo)"] --> proto["/proto (Protobuf Contracts)"]
    root --> backend["/backend-services"]
    root --> gowork["go.work"]

    proto --> gen_openapi["proto/buf.gen.yaml (UPDATED: openapiv2 plugin)"]

    backend --> gateway["/api-gateway (New API Gateway Module)"]
    gateway --> gateway_mod["go.mod"]
    gateway --> gateway_main["main.go (HTTP Server & Handlers)"]
    gateway --> gateway_cors["cors.go (CORS Handling Middleware)"]
    gateway --> gateway_test["main_test.go (HTTP Integration Tests)"]
```

> [!IMPORTANT]
> The new `api-gateway` service must be registered in the root [go.work](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/go.work) file:
> ```go
> use (
>     ./backend-services/api-gateway
> )
> ```

---

## 3. Step-by-Step Planning Checklist

### Phase 1: Annotating Protobuf Files & Code Generation

- [ ] **Annotate `auth.proto`**:
  - [ ] Add `import "google/api/annotations.proto";`
  - [ ] Add `option (google.api.http)` to Register, Login, ValidateToken, and SwitchOrg.
- [ ] **Annotate `ledger.proto`**:
  - [ ] Add `option (google.api.http)` to CreateJournalEntry and WatchJournalEntries.
- [ ] **Annotate `account.proto`**:
  - [ ] Add `option (google.api.http)` to CreateAccount, GetAccount, UpdateAccount, DeleteAccount, and ListAccounts.
- [ ] **Annotate `invoice.proto`**:
  - [ ] Add `option (google.api.http)` to CreateInvoice, GetInvoice, UpdateInvoice, PayInvoice, and ListInvoices.
- [ ] **Annotate `expense.proto`**:
  - [ ] Add `option (google.api.http)` to CreateBill, GetBill, UpdateBill, PayBill, and ListBills.
- [ ] **Annotate `reporting.proto`**:
  - [ ] Add `option (google.api.http)` to GetTrialBalance, GetBalanceSheet, and GetIncomeStatement.
- [ ] **Configure OpenAPI v2 Plugin in `buf.gen.yaml`**:
  - [ ] Add `protoc-gen-openapiv2` to generate Swagger specs into `proto/gen/openapiv2`.
- [ ] **Code Generation**:
  - [ ] Run `buf lint` and `buf format --diff` in `/proto`.
  - [ ] Execute `buf generate` to build gateway files (`*.pb.gw.go`) and OpenAPI JSON definitions.

### Phase 2: Gateway Server Implementation

- [ ] **Initialize Module**:
  - [ ] Create `backend-services/api-gateway/go.mod`.
  - [ ] Add dependencies for `github.com/grpc-ecosystem/grpc-gateway/v2/runtime` and Go gRPC.
- [ ] **HTTP Server Setup**:
  - [ ] Write `main.go` starting an HTTP server on port `8080`.
  - [ ] Create a `runtime.NewServeMux` mux instance.
- [ ] **Metadata Matcher Middleware**:
  - [ ] Configure `runtime.WithMetadata` dial option to forward the `Authorization` header to gRPC metadata.
- [ ] **Register Service Handlers**:
  - [ ] Register all 6 backend services using `Register<Service>HandlerFromEndpoint` pointing to their respective gRPC targets (read from environment variables with fallback defaults).
- [ ] **CORS Middleware**:
  - [ ] Implement `cors.go` wrapping the gateway HTTP handler.
  - [ ] Set `Access-Control-Allow-Origin` to `http://localhost:3000` (or dynamic based on origin checks).
  - [ ] Set allowed headers (`Content-Type`, `Authorization`, `x-service-token`) and methods (`GET`, `POST`, `PUT`, `DELETE`, `OPTIONS`).
  - [ ] Intercept `OPTIONS` requests and return `200 OK` status immediately.
- [ ] **Serve OpenAPI/Swagger**:
  - [ ] Add an HTTP handler serving the generated `swagger.json` file at `/swagger.json`.

### Phase 3: Testing & Verification

- [ ] **Unit Tests (Middleware)**:
  - [ ] Test the Custom Header Matcher behaves correctly.
  - [ ] Test the CORS middleware injects the correct header keys.
- [ ] **HTTP Integration Tests**:
  - [ ] Start a test HTTP gateway server using `httptest.NewServer`.
  - [ ] Mock the gRPC services.
  - [ ] Send HTTP requests using a standard Go `http.Client`.
  - [ ] Verify `OPTIONS` preflight returns `200 OK` with CORS headers.
  - [ ] Verify `POST /api/v1/auth/login` forwards the request payload and translates status codes.
  - [ ] Verify `GET /api/v1/reports/balance-sheet` forwards the `Authorization` header and returns JSON output.

---

## 4. Definition of Done (DoD)

| Category | Requirement | Verification Method |
| :--- | :--- | :--- |
| **Contracts** | Protobuf annotations compiled and HTTP gateway stubs generated | `buf lint` passes; `buf generate` exits with 0 and creates `*.pb.gw.go` |
| **Gateway Proxy** | Serves REST/JSON requests on HTTP port 8080 and maps them to gRPC targets | Integration tests verify HTTP requests invoke mocked gRPC calls |
| **JWT Passthrough** | `Authorization` headers are forwarded as gRPC metadata context | Mock checks assert backend gRPC calls receive `authorization` metadata keys |
| **CORS Policy** | Allows access from `http://localhost:3000` and immediately resolves OPTIONS requests | Preflight `OPTIONS` request returns 200 OK with `Access-Control-Allow-*` headers |
| **Swagger Schema** | Exposes Swagger/OpenAPI JSON specification at `/swagger.json` | Requesting `/swagger.json` returns valid OpenAPI documentation |
| **Monorepo Build** | Entire project compiles cleanly | `go build ./...` from root monorepo exits with 0 |

---

## 5. Out of Scope

- Hosting a visual Swagger UI dashboard in-binary.
- Dynamic route registration and discovery.
- Edge caching and HTTP rate-limiting inside the gateway.
