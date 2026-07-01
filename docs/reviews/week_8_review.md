# Code Review: Week 8 — API Gateway (REST/HTTP Bridge via grpc-gateway)

**Reviewer**: Luna (Code Reviewer)
**Verdict**: **PASS**

This document reviews the implementation of the `api-gateway` microservice, CORS handling, custom metadata header propagation, and Swagger schema serving for the Week 8 milestone.

---

## 1. Scope of Review

The review covers the following files:
1. [backend-services/api-gateway/main.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/api-gateway/main.go) — Gateway bootstrap, multiplexing, and endpoint registration.
2. [backend-services/api-gateway/cors.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/api-gateway/cors.go) — CORS middleware and OPTIONS preflight handshakes.
3. [backend-services/api-gateway/main_test.go](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/backend-services/api-gateway/main_test.go) — Integration HTTP tests verifying CORS, forwarding, and code translation.
4. [proto/buf.gen.yaml](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/proto/buf.gen.yaml) — BSR Remote plugin settings and OpenAPI merging configurations.

---

## 2. Evaluation & Findings

### 2.1 Router Mapping & Stubs Compilation
- **Status**: **PASS**
- All 6 backend services (Auth, Ledger, Account, Invoice, Expense, Reporting) are annotated with `google.api.http` properties.
- Stubs are successfully compiled via remote BSR plugins, decoupling developers from local protoc plugin dependencies.

### 2.2 Header Propagation & Tenant Isolation
- **Status**: **PASS**
- The gateway uses `runtime.WithIncomingHeaderMatcher(customHeaderMatcher)` to map HTTP `Authorization` and `x-service-token` headers.
- This maps the headers to outgoing gRPC metadata context, guaranteeing JWT claims and replication service tokens are propagated correctly. Without this, Row-Level Security checks would reject the translated REST requests.

### 2.3 CORS Preflight Handshake
- **Status**: **PASS**
- The `withCORS` middleware intercepts HTTP `OPTIONS` calls and returns `200 OK` immediately, resolving the browser preflight challenge.
- Sets standard CORS headers permitting the local frontend origin `http://localhost:3000` to interact with backend endpoints.

### 2.4 OpenAPI Specs Merging
- **Status**: **PASS**
- Added `allow_merge=true` and `merge_file_name=apidocs` to `buf.gen.yaml`, compiling all specs into a single `apidocs.swagger.json`.
- The gateway serves this file at `/swagger.json`, preventing 404 resource errors and facilitating API client code generation.

---

## 3. Testing Quality
- The integration test suite (`main_test.go`) is high-quality. It spins up a test HTTP server on a random port, registers a mock gRPC backend, and checks headers forwarding, CORS responses, and status code translation (e.g. mapping gRPC `PermissionDenied` to HTTP `403 Forbidden`).
