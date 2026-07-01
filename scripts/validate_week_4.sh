#!/bin/bash

# Determine project root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "============================================="
echo "Week 4 Verification Script"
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

# 4. go test -v -count=1 ./backend-services/auth/domain/...
echo -e "\n--- Running auth domain tests ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/auth/domain/...
GO_AUTH_DOMAIN_EXIT=$?
if [ $GO_AUTH_DOMAIN_EXIT -ne 0 ]; then
  echo "❌ auth domain tests failed"
  FAILED=1
else
  echo "✅ auth domain tests passed"
fi

# 5. go test -v -count=1 ./backend-services/auth/db/...
echo -e "\n--- Running auth db integration tests (RLS isolation) ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/auth/db/...
GO_AUTH_DB_EXIT=$?
if [ $GO_AUTH_DB_EXIT -ne 0 ]; then
  echo "❌ auth db integration tests failed"
  FAILED=1
else
  echo "✅ auth db integration tests passed"
fi

# 6. go test -v -count=1 ./backend-services/auth/server/...
echo -e "\n--- Running auth server tests (E2E registration and seeding) ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/auth/server/...
GO_AUTH_SERVER_EXIT=$?
if [ $GO_AUTH_SERVER_EXIT -ne 0 ]; then
  echo "❌ auth server tests failed"
  FAILED=1
else
  echo "✅ auth server tests passed"
fi

# 7. go test -v -count=1 ./backend-services/account/...
echo -e "\n--- Running account service tests ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/account/...
GO_ACCOUNT_EXIT=$?
if [ $GO_ACCOUNT_EXIT -ne 0 ]; then
  echo "❌ account service tests failed"
  FAILED=1
else
  echo "✅ account service tests passed"
fi

# 8. go test -v -count=1 ./backend-services/ledger/...
echo -e "\n--- Running ledger service tests ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/ledger/...
GO_LEDGER_EXIT=$?
if [ $GO_LEDGER_EXIT -ne 0 ]; then
  echo "❌ ledger service tests failed"
  FAILED=1
else
  echo "✅ ledger service tests passed"
fi

echo -e "\n============================================="
if [ $FAILED -eq 0 ]; then
  echo "🎉 All Week 4 verification checks passed successfully!"
  exit 0
else
  echo "❌ Some Week 4 verification checks failed."
  exit 1
fi
