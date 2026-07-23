#!/bin/bash

# Next-Gen Accounting Platform - Dev Environment Launcher
# Launches local PostgreSQL, backend gRPC services, and frontend dashboard concurrently.

# Ensure we terminate all background processes on exit (Ctrl+C)
trap cleanup INT TERM EXIT

cleanup() {
    echo -e "\n============================================="
    echo "Stopping all services..."
    echo "============================================="
    
    # Tear down docker compose containers
    docker compose down
    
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

# 2. Start all backend services using docker compose
echo "--> Starting all backend services via Docker Compose..."
docker compose up -d --build

# 3. Wait for all services to be healthy
echo "--> Waiting for backend services to be healthy..."
until curl -sSf http://localhost:8080/swagger/ >/dev/null 2>&1; do
    sleep 1
done
echo "✅ Backend services are healthy."

# Give microservices a second to bind to ports
sleep 3.0

# # 9. Start Next.js Frontend Dashboard (Port 3000)
# echo "--> Starting Next.js Frontend Dashboard (http://localhost:3000)..."
# cd frontend
# npm install
# npm run dev

# Wait for all background jobs to finish
wait
