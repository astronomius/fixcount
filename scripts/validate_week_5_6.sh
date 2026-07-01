#!/bin/bash

# Determine project root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "============================================="
echo "Week 5-6 Verification Script"
echo "Project Root: $PROJECT_ROOT"
echo "============================================="

FAILED=0

# Determine docker compose command to use
DOCKER_CMD="docker compose"
if ! docker compose version &> /dev/null; then
  if command -v docker-compose &> /dev/null; then
    DOCKER_CMD="docker-compose"
  else
    DOCKER_CMD=""
  fi
fi

# 1. Verify database is started or start it via docker-compose if needed
echo -e "\n--- Checking database and starting if needed ---"
if [ -z "$DOCKER_CMD" ]; then
  echo "⚠️ Warning: docker command not found. Skipping database startup checks."
else
  # Check if postgres container is running and healthy
  if $DOCKER_CMD ps postgres 2>/dev/null | grep -q "healthy"; then
    echo "✅ Postgres database is already running and healthy."
  else
    echo "Postgres is not running or not healthy. Attempting to start it..."
    $DOCKER_CMD up -d postgres
    
    echo "Waiting for database to be healthy..."
    HEALTHY=0
    for i in {1..30}; do
      if $DOCKER_CMD ps postgres 2>/dev/null | grep -q "healthy"; then
        echo "Database is healthy!"
        HEALTHY=1
        break
      fi
      echo -n "."
      sleep 1
    done
    echo ""
    if [ $HEALTHY -eq 0 ]; then
      echo "❌ Database failed to start or become healthy within 30 seconds."
      FAILED=1
    fi
  fi
fi

# 2. buf lint inside /proto
echo -e "\n--- Running buf lint inside /proto ---"
cd "$PROJECT_ROOT/proto" || exit 1
if command -v buf &> /dev/null; then
  buf lint
  BUF_LINT_EXIT=$?
else
  echo "Local buf not found, using npx..."
  npx @bufbuild/buf lint
  BUF_LINT_EXIT=$?
fi

if [ $BUF_LINT_EXIT -ne 0 ]; then
  echo "❌ buf lint failed with exit code $BUF_LINT_EXIT"
  FAILED=1
else
  echo "✅ buf lint passed"
fi

# 3. buf format --diff inside /proto
echo -e "\n--- Running buf format --diff inside /proto ---"
cd "$PROJECT_ROOT/proto" || exit 1
if command -v buf &> /dev/null; then
  buf format --diff
  BUF_FMT_EXIT=$?
else
  echo "Local buf not found, using npx..."
  npx @bufbuild/buf format --diff
  BUF_FMT_EXIT=$?
fi

if [ $BUF_FMT_EXIT -ne 0 ]; then
  echo "❌ buf format --diff failed with exit code $BUF_FMT_EXIT"
  FAILED=1
else
  echo "✅ buf format --diff passed"
fi

# 4. go test -v -count=1 ./backend-services/invoice/domain/...
echo -e "\n--- Running invoice domain tests ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/invoice/domain/...
GO_INV_DOMAIN_EXIT=$?
if [ $GO_INV_DOMAIN_EXIT -ne 0 ]; then
  echo "❌ invoice domain tests failed"
  FAILED=1
else
  echo "✅ invoice domain tests passed"
fi

# 5. go test -v -count=1 ./backend-services/invoice/db/...
echo -e "\n--- Running invoice db integration tests (RLS isolation) ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/invoice/db/...
GO_INV_DB_EXIT=$?
if [ $GO_INV_DB_EXIT -ne 0 ]; then
  echo "❌ invoice db integration tests failed"
  FAILED=1
else
  echo "✅ invoice db integration tests passed"
fi

# 6. go test -v -count=1 ./backend-services/invoice/server/...
echo -e "\n--- Running invoice server tests (mock ledger posting and rollbacks) ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/invoice/server/...
GO_INV_SERVER_EXIT=$?
if [ $GO_INV_SERVER_EXIT -ne 0 ]; then
  echo "❌ invoice server tests failed"
  FAILED=1
else
  echo "✅ invoice server tests passed"
fi

# 7. go test -v -count=1 ./backend-services/expense/domain/...
echo -e "\n--- Running expense domain tests ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/expense/domain/...
GO_EXP_DOMAIN_EXIT=$?
if [ $GO_EXP_DOMAIN_EXIT -ne 0 ]; then
  echo "❌ expense domain tests failed"
  FAILED=1
else
  echo "✅ expense domain tests passed"
fi

# 8. go test -v -count=1 ./backend-services/expense/db/...
echo -e "\n--- Running expense db integration tests (RLS isolation) ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/expense/db/...
GO_EXP_DB_EXIT=$?
if [ $GO_EXP_DB_EXIT -ne 0 ]; then
  echo "❌ expense db integration tests failed"
  FAILED=1
else
  echo "✅ expense db integration tests passed"
fi

# 9. go test -v -count=1 ./backend-services/expense/server/...
echo -e "\n--- Running expense server tests (mock ledger posting and rollbacks) ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/expense/server/...
GO_EXP_SERVER_EXIT=$?
if [ $GO_EXP_SERVER_EXIT -ne 0 ]; then
  echo "❌ expense server tests failed"
  FAILED=1
else
  echo "✅ expense server tests passed"
fi

echo -e "\n============================================="
if [ $FAILED -eq 0 ]; then
  echo "🎉 All Week 5-6 verification checks passed successfully!"
  exit 0
else
  echo "❌ Some Week 5-6 verification checks failed."
  exit 1
fi
