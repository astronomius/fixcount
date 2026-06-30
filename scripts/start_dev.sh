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
    if [ -n "$LEDGER_PID" ]; then
        kill "$LEDGER_PID" 2>/dev/null
    fi
    if [ -n "$ACCOUNT_PID" ]; then
        kill "$ACCOUNT_PID" 2>/dev/null
    fi
    
    # Option: keep database running or stop it
    # docker compose down
    
    echo "Services stopped successfully."
}

echo "============================================="
echo "Starting Next-Gen Accounting Platform..."
echo "============================================="

# 1. Start PostgreSQL
echo "--> Starting local PostgreSQL database via Docker..."
docker compose up -d postgres || docker compose up -d

# Wait for DB to be healthy
echo "--> Waiting for database to be healthy..."
until docker exec self_accounting_postgres pg_isready -U ledger_svc_user -d accounting_ledger >/dev/null 2>&1; do
    sleep 1
done
echo "✅ Database is healthy."

# 2. Run migrations
echo "--> Running ledger migrations..."
# In future weeks, migrations can run here. Integration tests run them automatically for now.

# 3. Start Ledger Service (gRPC Port 50051)
echo "--> Starting Ledger Service (gRPC on port 50051)..."
go run ./backend-services/ledger/main.go &
LEDGER_PID=$!

# 4. Start Account Service (gRPC Port 50052)
echo "--> Starting Account Service (gRPC on port 50052)..."
go run ./backend-services/account/main.go &
ACCOUNT_PID=$!

# Give microservices a second to bind to ports
sleep 1.5

# 5. Start Next.js Frontend Dashboard (Port 3000)
echo "--> Starting Next.js Frontend Dashboard (http://localhost:3000)..."
cd frontend
npm install
npm run dev

# Wait for all background jobs to finish
wait
