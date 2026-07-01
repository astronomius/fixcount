#!/bin/bash

# Determine project root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "============================================="
echo "Week 3 Verification Script"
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

# 1. buf lint inside /proto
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

# 2. buf format --diff inside /proto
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

# 3. go test -v ./backend-services/account/domain/...
echo -e "\n--- Running account domain unit tests ---"
cd "$PROJECT_ROOT" || exit 1
go test -v ./backend-services/account/domain/...
GO_DOMAIN_EXIT=$?

if [ $GO_DOMAIN_EXIT -ne 0 ]; then
  echo "❌ account domain unit tests failed with exit code $GO_DOMAIN_EXIT"
  FAILED=1
else
  echo "✅ account domain unit tests passed"
fi

# 4. Verify database is started or start it via docker-compose if needed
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

# 5. go test -v ./backend-services/account/db/...
echo -e "\n--- Running account database integration tests ---"
cd "$PROJECT_ROOT" || exit 1
go test -v ./backend-services/account/db/...
GO_DB_EXIT=$?

if [ $GO_DB_EXIT -ne 0 ]; then
  echo "❌ account database integration tests failed with exit code $GO_DB_EXIT"
  FAILED=1
else
  echo "✅ account database integration tests passed"
fi

echo -e "\n============================================="
if [ $FAILED -eq 0 ]; then
  echo "🎉 All Week 3 verification checks passed successfully!"
  exit 0
else
  echo "❌ Some Week 3 verification checks failed."
  exit 1
fi
