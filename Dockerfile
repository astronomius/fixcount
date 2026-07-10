FROM golang:1.25-bookworm AS builder

# Install build dependencies for go-duckdb (requires CGo)
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    ca-certificates \
    git \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /workspace

# Copy workspace configuration and module files
COPY go.work go.work.sum go.mod go.sum ./
COPY backend-services/auth/go.mod backend-services/auth/
COPY backend-services/account/go.mod backend-services/account/
COPY backend-services/ledger/go.mod backend-services/ledger/
COPY backend-services/invoice/go.mod backend-services/invoice/
COPY backend-services/expense/go.mod backend-services/expense/
COPY backend-services/reporting/go.mod backend-services/reporting/
COPY backend-services/api-gateway/go.mod backend-services/api-gateway/
COPY backend-services/libs/go.mod backend-services/libs/

RUN go mod download

# Copy source code
COPY proto/ proto/
COPY backend-services/libs/ backend-services/libs/
COPY backend-services/auth/ backend-services/auth/
COPY backend-services/account/ backend-services/account/
COPY backend-services/ledger/ backend-services/ledger/
COPY backend-services/invoice/ backend-services/invoice/
COPY backend-services/expense/ backend-services/expense/
COPY backend-services/reporting/ backend-services/reporting/
COPY backend-services/api-gateway/ backend-services/api-gateway/

# Build targets
FROM builder AS auth-builder
RUN CGO_ENABLED=0 go build -o /bin/auth-service ./backend-services/auth/main.go

FROM builder AS account-builder
RUN CGO_ENABLED=0 go build -o /bin/account-service ./backend-services/account/main.go

FROM builder AS ledger-builder
RUN CGO_ENABLED=0 go build -o /bin/ledger-service ./backend-services/ledger/main.go

FROM builder AS invoice-builder
RUN CGO_ENABLED=0 go build -o /bin/invoice-service ./backend-services/invoice/main.go

FROM builder AS expense-builder
RUN CGO_ENABLED=0 go build -o /bin/expense-service ./backend-services/expense/main.go

# Note: reporting-service needs CGO_ENABLED=1 because of go-duckdb
FROM builder AS reporting-builder
RUN CGO_ENABLED=1 go build -o /bin/reporting-service ./backend-services/reporting/main.go

FROM builder AS api-gateway-builder
RUN CGO_ENABLED=0 go build -o /bin/api-gateway ./backend-services/api-gateway/

# Runner images
FROM debian:bookworm-slim AS auth-service
COPY --from=auth-builder /bin/auth-service /bin/auth-service
ENTRYPOINT ["/bin/auth-service"]

FROM debian:bookworm-slim AS account-service
COPY --from=account-builder /bin/account-service /bin/account-service
ENTRYPOINT ["/bin/account-service"]

FROM debian:bookworm-slim AS ledger-service
COPY --from=ledger-builder /bin/ledger-service /bin/ledger-service
ENTRYPOINT ["/bin/ledger-service"]

FROM debian:bookworm-slim AS invoice-service
COPY --from=invoice-builder /bin/invoice-service /bin/invoice-service
ENTRYPOINT ["/bin/invoice-service"]

FROM debian:bookworm-slim AS expense-service
COPY --from=expense-builder /bin/expense-service /bin/expense-service
ENTRYPOINT ["/bin/expense-service"]

FROM debian:bookworm-slim AS reporting-service
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=reporting-builder /bin/reporting-service /bin/reporting-service
ENTRYPOINT ["/bin/reporting-service"]

FROM debian:bookworm-slim AS api-gateway
WORKDIR /workspace
COPY proto/gen/openapiv2/apidocs.swagger.json ./proto/gen/openapiv2/apidocs.swagger.json
COPY --from=api-gateway-builder /bin/api-gateway /bin/api-gateway
WORKDIR /workspace/backend-services/api-gateway
ENTRYPOINT ["/bin/api-gateway"]
