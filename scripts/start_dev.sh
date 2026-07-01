#!/bin/bash

# Next-Gen Accounting Platform - Dev Environment Launcher
# Launches local PostgreSQL, backend gRPC services, and frontend dashboard concurrently.

# Ensure we terminate all background processes on exit (Ctrl+C)
trap cleanup INT TERM EXIT

cleanup() {
    echo -e "\n============================================="
    echo "Stopping all services..."
    echo "============================================="
    
    # Kill background jobs
    if [ -n "$AUTH_PID" ]; then
        kill "$AUTH_PID" 2>/dev/null
    fi
    if [ -n "$LEDGER_PID" ]; then
        kill "$LEDGER_PID" 2>/dev/null
    fi
    if [ -n "$ACCOUNT_PID" ]; then
        kill "$ACCOUNT_PID" 2>/dev/null
    fi
    if [ -n "$INVOICE_PID" ]; then
        kill "$INVOICE_PID" 2>/dev/null
    fi
    if [ -n "$EXPENSE_PID" ]; then
        kill "$EXPENSE_PID" 2>/dev/null
    fi
    if [ -n "$REPORTING_PID" ]; then
        kill "$REPORTING_PID" 2>/dev/null
    fi
    if [ -n "$GATEWAY_PID" ]; then
        kill "$GATEWAY_PID" 2>/dev/null
    fi
    
    # Option: keep database running or stop it
    # docker compose down
    
    echo "Services stopped successfully."
}

echo "============================================="
echo "Starting Next-Gen Accounting Platform..."
echo "============================================="

# Export shared secrets for service authorization and JWT signature validation
export JWT_SECRET="super-secure-jwt-signing-key-secret-change-me"
export SERVICE_TOKEN="preshared-service-replications-token-auth"

# 1. Start PostgreSQL
echo "--> Starting local PostgreSQL database via Docker..."
docker compose up -d postgres || docker compose up -d

# Wait for DB to be healthy
echo "--> Waiting for database to be healthy..."
until docker exec self_accounting_postgres pg_isready -U ledger_svc_user -d accounting_ledger >/dev/null 2>&1; do
    sleep 1
done
echo "✅ Database is healthy."

# 2. Start Auth Service (gRPC Port 50050)
echo "--> Starting Auth Service (gRPC on port 50050)..."
go run ./backend-services/auth/main.go &
AUTH_PID=$!

# 3. Start Ledger Service (gRPC Port 50051)
echo "--> Starting Ledger Service (gRPC on port 50051)..."
go run ./backend-services/ledger/main.go &
LEDGER_PID=$!

# 4. Start Account Service (gRPC Port 50052)
echo "--> Starting Account Service (gRPC on port 50052)..."
go run ./backend-services/account/main.go &
ACCOUNT_PID=$!

# 5. Start Invoice Service (gRPC Port 50053)
echo "--> Starting Invoice Service (gRPC on port 50053)..."
go run ./backend-services/invoice/main.go &
INVOICE_PID=$!

# 6. Start Expense Service (gRPC Port 50054)
echo "--> Starting Expense Service (gRPC on port 50054)..."
go run ./backend-services/expense/main.go &
EXPENSE_PID=$!

# 7. Start Reporting Service (gRPC Port 50056)
echo "--> Starting Reporting Service (gRPC on port 50056)..."
go run ./backend-services/reporting/main.go &
REPORTING_PID=$!

# 8. Start API Gateway (HTTP Port 8080)
echo "--> Starting API Gateway (HTTP on port 8080)..."
export AUTH_SERVICE_ADDR="localhost:50051"
export ACCOUNT_SERVICE_ADDR="localhost:50052"
export LEDGER_SERVICE_ADDR="localhost:50053"
export INVOICE_SERVICE_ADDR="localhost:50054"
export EXPENSE_SERVICE_ADDR="localhost:50055"
export REPORTING_SERVICE_ADDR="localhost:50056"
go run ./backend-services/api-gateway/main.go &
GATEWAY_PID=$!

# Give microservices a second to bind to ports
sleep 3.0

# 9. Start Next.js Frontend Dashboard (Port 3000)
echo "--> Starting Next.js Frontend Dashboard (http://localhost:3000)..."
cd frontend
npm install
npm run dev

# Wait for all background jobs to finish
wait
