# PRD: Week 8 — API Gateway (REST/HTTP Bridge via grpc-gateway)

## Problem Statement

Web browsers and frontend clients (such as Next.js running in the browser) cannot easily communicate directly over raw gRPC. They require standard HTTP/JSON (REST) endpoints to perform operations. Without a unified gateway translating incoming HTTP requests to gRPC backend invocations, the Next.js frontend will be unable to call microservices directly. Furthermore, this gateway must handle authentication token propagation (forwarding the JWT `Authorization` header to gRPC metadata) and Cross-Origin Resource Sharing (CORS) policies to ensure safe web browser communication.

## Solution

Build `api-gateway`, a lightweight reverse-proxy server that translates REST/JSON HTTP calls into gRPC microservice invocations using the standard `grpc-gateway` plugin. We will configure routing rules directly inside the Protobuf contracts (`proto/`) using the `google.api.http` annotations. The gateway will:
- Listen on HTTP port `8080` and route requests to the respective backend microservices (Auth, Ledger, Account, Invoice, Expense, Reporting).
- Forward HTTP `Authorization` headers as gRPC metadata to ensure tenant security contexts are propagated.
- Configure CORS allowlists to permit requests from the local Next.js frontend (`http://localhost:3000`).
- Generate and expose Swagger/OpenAPI 2.0 specifications to facilitate API documentation.

## User Stories

1. As a frontend developer, I want to call standard REST/JSON endpoints (like `POST /api/v1/auth/login`) from Next.js, so that I can easily authenticate users without needing a custom gRPC client in the browser.
2. As a tenant administrator, I want my HTTP `Authorization` header to be safely passed to the backend services, so that Row-Level Security policies are correctly evaluated for my organization.
3. As a web browser client, I want the API Gateway to handle CORS preflight checks (`OPTIONS` requests), so that my calls from `http://localhost:3000` are not blocked by browser origin policies.
4. As an integration tester, I want to access a Swagger/OpenAPI spec of the API, so that I can automatically test all endpoints and verify contract schemas.

## Implementation Decisions

### 1. Protobuf Annotations (`grpc-gateway`)
Add `google.api.http` routing options to existing Protobuf definitions. Example route mappings:

#### Auth Service (`proto/accounting/v1/auth.proto`)
- `Register`: `POST /api/v1/auth/register` (body: `"user"`)
- `Login`: `POST /api/v1/auth/login` (body: `*`)
- `ValidateToken`: `POST /api/v1/auth/validate` (body: `*`)
- `SwitchOrg`: `POST /api/v1/auth/switch-org` (body: `*`)

#### Ledger Service (`proto/accounting/v1/ledger.proto`)
- `CreateJournalEntry`: `POST /api/v1/ledger/entries` (body: `"entry"`)
- `WatchJournalEntries`: `GET /api/v1/ledger/entries`

#### Account Service (`proto/accounting/v1/account.proto`)
- `CreateAccount`: `POST /api/v1/accounts` (body: `"account"`)
- `GetAccount`: `GET /api/v1/accounts/{id}`
- `UpdateAccount`: `PUT /api/v1/accounts/{id}` (body: `"account"`)
- `DeleteAccount`: `DELETE /api/v1/accounts/{id}`
- `ListAccounts`: `GET /api/v1/accounts`

#### Invoice Service (`proto/accounting/v1/invoice.proto`)
- `CreateInvoice`: `POST /api/v1/invoices` (body: `"invoice"`)
- `GetInvoice`: `GET /api/v1/invoices/{id}`
- `UpdateInvoice`: `PUT /api/v1/invoices/{id}` (body: `"invoice"`)
- `PayInvoice`: `POST /api/v1/invoices/{id}/pay` (body: `*`)
- `ListInvoices`: `GET /api/v1/invoices`

#### Expense Service (`proto/accounting/v1/expense.proto`)
- `CreateBill`: `POST /api/v1/bills` (body: `"bill"`)
- `GetBill`: `GET /api/v1/bills/{id}`
- `UpdateBill`: `PUT /api/v1/bills/{id}` (body: `"bill"`)
- `PayBill`: `POST /api/v1/bills/{id}/pay` (body: `*`)
- `ListBills`: `GET /api/v1/bills`

#### Reporting Service (`proto/accounting/v1/reporting.proto`)
- `GetTrialBalance`: `GET /api/v1/reports/trial-balance`
- `GetBalanceSheet`: `GET /api/v1/reports/balance-sheet`
- `GetIncomeStatement`: `GET /api/v1/reports/income-statement`

### 2. Authorization Header Passthrough Middleware
The gateway will implement a custom header matcher (`runtime.WithMetadata`) to automatically forward client-provided HTTP `Authorization` headers (e.g., `Bearer <JWT>`) into the outgoing gRPC context metadata. 

```go
func CustomHeaderMatcher(key string) (string, bool) {
    switch strings.ToLower(key) {
    case "authorization":
        return "authorization", true
    default:
        return runtime.DefaultHeaderMatcher(key)
    }
}
```

### 3. CORS Middleware Configuration
To allow client-side web browser requests from the frontend origin, the API Gateway must intercept incoming requests and inject standard CORS response headers:
- `Access-Control-Allow-Origin`: `http://localhost:3000` (or `*` in development)
- `Access-Control-Allow-Methods`: `GET, POST, PUT, DELETE, OPTIONS`
- `Access-Control-Allow-Headers`: `Content-Type, Authorization, x-service-token`
- **OPTIONS Handling**: Intercept all HTTP `OPTIONS` requests and return a `200 OK` status immediately, completing the browser's CORS preflight handshake.

### 4. OpenAPI / Swagger Documentation
We will update `buf.gen.yaml` to include the `protoc-gen-openapiv2` plugin. This plugin will output a merged OpenAPI JSON specification representing all service routes. The gateway will expose this JSON file at `/swagger.json` to facilitate documentation.

## Testing Decisions

### Seam Testing Approach
1. **Unit Tests (Logic Seam)**:
   - Validate that CORS headers are correctly appended to outgoing HTTP responses.
   - Validate that the custom header matcher maps `Authorization` headers correctly.
2. **Integration Tests (CORS & Gateway Translation Seam)**:
   - Spin up a test HTTP server running the API Gateway, and mock the backend gRPC services.
   - Send test HTTP requests (using standard Go `net/http/httptest`) and verify that:
     - `OPTIONS` requests return 200 OK with correct CORS header entries.
     - `GET /api/v1/accounts` maps correctly to gRPC client calls, and forwards metadata.
     - Invalid JWT headers return `401 Unauthorized` propagated from backend gRPC status codes (e.g. `codes.Unauthenticated` ➔ `401`).
     - Valid payload structures return `200 OK` with JSON-serialized body payloads.

## Out of Scope

- Hosting a visual Swagger UI dashboard inside the binary (the gateway exposes raw `/swagger.json` only; visualization is deferred to external tools).
- Implementing rate-limiting, SSL termination, or custom request caching directly inside the gateway binary (production infrastructure concerns deferred to standard API proxies like Nginx or Envoy).
- Dynamic backend route registration (backend gRPC servers and ports are statically configured via environment variables on boot).
