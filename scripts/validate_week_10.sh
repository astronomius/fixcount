#!/bin/bash
set -e

# Next-Gen Accounting Platform - Week 10 E2E Verification Script
# Launches all services, runs migrations, executes seed_demo.go API assertions, and cleans up.

# Ensure we terminate all background processes on exit
trap cleanup INT TERM EXIT

cleanup() {
    echo -e "\n============================================="
    echo "Stopping all background microservices..."
    echo "============================================="
    
    # Kill background jobs
    if [ -n "$GATEWAY_PID" ]; then
        kill "$GATEWAY_PID" 2>/dev/null
    fi
    if [ -n "$REPORTING_PID" ]; then
        kill "$REPORTING_PID" 2>/dev/null
    fi
    if [ -n "$EXPENSE_PID" ]; then
        kill "$EXPENSE_PID" 2>/dev/null
    fi
    if [ -n "$INVOICE_PID" ]; then
        kill "$INVOICE_PID" 2>/dev/null
    fi
    if [ -n "$ACCOUNT_PID" ]; then
        kill "$ACCOUNT_PID" 2>/dev/null
    fi
    if [ -n "$LEDGER_PID" ]; then
        kill "$LEDGER_PID" 2>/dev/null
    fi
    if [ -n "$AUTH_PID" ]; then
        kill "$AUTH_PID" 2>/dev/null
    fi
    
    echo "All microservices stopped safely."
}

echo "============================================="
echo "Week 10 E2E Integration Verification"
echo "============================================="

# 0. Clean up any lingering microservices bound to our ports
echo "--> Cleaning up any lingering microservice processes on ports..."
pkill -f "api-gateway" || true
for port in 50051 50052 50053 50054 50055 50056 8080; do
    pid=$(lsof -t -i:$port 2>/dev/null || true)
    if [ -n "$pid" ]; then
        echo "Killing process $pid bound to port $port"
        kill -9 $pid 2>/dev/null || true
    fi
done

# Export shared secrets for JWT signature validation & replication auth
export JWT_SECRET="super-secure-jwt-signing-key-secret-change-me"
export SERVICE_TOKEN="preshared-service-replications-token-auth"

# Export service addresses bound to 127.0.0.1 (forces IPv4 over IPv6 name resolution issues on macOS)
export AUTH_SERVICE_ADDR="127.0.0.1:50051"
export ACCOUNT_SERVICE_ADDR="127.0.0.1:50052"
export LEDGER_SERVICE_ADDR="127.0.0.1:50053"
export INVOICE_SERVICE_ADDR="127.0.0.1:50054"
export EXPENSE_SERVICE_ADDR="127.0.0.1:50055"
export REPORTING_SERVICE_ADDR="127.0.0.1:50056"

# 1. Start PostgreSQL
echo "--> Starting local PostgreSQL database via Docker..."
docker compose up -d postgres || docker compose up -d

# Wait for DB to be healthy
echo "--> Waiting for database to be healthy..."
until docker exec self_accounting_postgres pg_isready -U ledger_svc_user -d accounting_ledger >/dev/null 2>&1; do
    sleep 1
done
echo "✅ Database is healthy."

# 2. Run Database migrations
echo "--> Wiping & Re-running database migrations..."
docker exec -i self_accounting_postgres psql -U ledger_svc_user -d accounting_ledger -c "
    DROP POLICY IF EXISTS tenant_entry_lines_policy ON entry_lines;
    DROP POLICY IF EXISTS tenant_journal_entries_policy ON journal_entries;
    DROP POLICY IF EXISTS tenant_accounts_policy ON accounts;
    DROP TABLE IF EXISTS entry_lines CASCADE;
    DROP TABLE IF EXISTS journal_entries CASCADE;
    DROP TABLE IF EXISTS accounts CASCADE;
    DROP TABLE IF EXISTS auth_users CASCADE;
    DROP TABLE IF EXISTS invoice_payments CASCADE;
    DROP TABLE IF EXISTS invoice_lines CASCADE;
    DROP TABLE IF EXISTS invoices CASCADE;
    DROP TABLE IF EXISTS bill_payments CASCADE;
    DROP TABLE IF EXISTS bill_lines CASCADE;
    DROP TABLE IF EXISTS bills CASCADE;
    DROP TABLE IF EXISTS memberships CASCADE;
    DROP TABLE IF EXISTS organizations CASCADE;
    DROP TABLE IF EXISTS users CASCADE;
" >/dev/null

MIGRATIONS=(
    "backend-services/auth/db/migrations/000001_create_auth_schema.up.sql"
    "backend-services/account/db/migrations/000001_create_accounts.up.sql"
    "backend-services/account/db/migrations/000002_enable_rls.up.sql"
    "backend-services/ledger/db/migrations/000001_create_journal_entries.up.sql"
    "backend-services/ledger/db/migrations/000002_create_entry_lines.up.sql"
    "backend-services/ledger/db/migrations/000003_add_pagination_index.up.sql"
    "backend-services/ledger/db/migrations/000004_enable_rls.up.sql"
    "backend-services/invoice/db/migrations/000001_create_invoice_schema.up.sql"
    "backend-services/expense/db/migrations/000001_create_expense_schema.up.sql"
)

for file in "${MIGRATIONS[@]}"; do
    echo "Executing migration: $file"
    docker exec -i self_accounting_postgres psql -U ledger_svc_user -d accounting_ledger < "$file" >/dev/null
done
echo "✅ Database schema initialized."

# 3. Boot all 7 Services in background
echo "--> Launching microservices..."

go run ./backend-services/auth/main.go &
AUTH_PID=$!

go run ./backend-services/ledger/main.go &
LEDGER_PID=$!

go run ./backend-services/account/main.go &
ACCOUNT_PID=$!

go run ./backend-services/invoice/main.go &
INVOICE_PID=$!

go run ./backend-services/expense/main.go &
EXPENSE_PID=$!

go run ./backend-services/reporting/main.go &
REPORTING_PID=$!

# api-gateway has multi-file main package (main.go, cors.go), run directory instead of main.go
go run ./backend-services/api-gateway/ &
GATEWAY_PID=$!

# 4. Wait for all backend service ports and API Gateway to bind
echo "--> Waiting for all microservices (ports 50051-50056, 8080) to bind..."
for port in 50051 50052 50053 50054 50055 50056 8080; do
    COUNTER=0
    TIMEOUT=30
    until nc -z localhost $port >/dev/null 2>&1; do
        sleep 0.5
        COUNTER=$((COUNTER + 1))
        if [ $COUNTER -ge $((TIMEOUT * 2)) ]; then
            echo "❌ Timeout: Service on port $port failed to bind."
            exit 1
        fi
    done
    echo "✅ Port $port is active."
done
echo "✅ All microservices are healthy and running."

# 5. Execute E2E Seeder and Assertions
echo ""
echo "--- Running Go E2E Seeder program ---"
go run scripts/seed_demo.go
echo "✅ E2E Seeder program completed successfully!"

echo ""
echo "============================================="
echo "🎉 All Week 10 E2E checks passed successfully!"
echo "============================================="
