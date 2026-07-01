#!/bin/bash

# Determine project root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "============================================="
echo "Week 7 Verification Script"
echo "Project Root: $PROJECT_ROOT"
echo "============================================="

FAILED=0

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

# 3. go test -v ./backend-services/reporting/domain/...
echo -e "\n--- Running reporting domain tests (tree rollup algorithms) ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/reporting/domain/...
GO_REP_DOMAIN_EXIT=$?
if [ $GO_REP_DOMAIN_EXIT -ne 0 ]; then
  echo "❌ reporting domain tests failed"
  FAILED=1
else
  echo "✅ reporting domain tests passed"
fi

# 4. go test -v ./backend-services/reporting/tests/...
echo -e "\n--- Running reporting integration tests (checkpoints, isolation, SLAs) ---"
cd "$PROJECT_ROOT" || exit 1
go test -v -count=1 ./backend-services/reporting/tests/...
GO_REP_TESTS_EXIT=$?
if [ $GO_REP_TESTS_EXIT -ne 0 ]; then
  echo "❌ reporting integration tests failed"
  FAILED=1
else
  echo "✅ reporting integration tests passed"
fi

echo -e "\n============================================="
if [ $FAILED -eq 0 ]; then
  echo "🎉 All Week 7 verification checks passed successfully!"
  exit 0
else
  echo "❌ Some Week 7 verification checks failed."
  exit 1
fi
