#!/bin/bash

# Determine project root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "============================================="
echo "Week 1 Verification Script"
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

# 3. go build ./... at root
echo -e "\n--- Running go build ./... at root ---"
cd "$PROJECT_ROOT" || exit 1
go build ./...
GO_BUILD_EXIT=$?

if [ $GO_BUILD_EXIT -ne 0 ]; then
  echo "❌ go build ./... failed with exit code $GO_BUILD_EXIT"
  FAILED=1
else
  echo "✅ go build ./... passed"
fi

# 4. npm run build inside /frontend
echo -e "\n--- Running npm run build inside /frontend ---"
cd "$PROJECT_ROOT/frontend" || exit 1
npm run build
NPM_BUILD_EXIT=$?

if [ $NPM_BUILD_EXIT -ne 0 ]; then
  echo "❌ npm run build failed with exit code $NPM_BUILD_EXIT"
  FAILED=1
else
  echo "✅ npm run build passed"
fi

echo -e "\n============================================="
if [ $FAILED -eq 0 ]; then
  echo "🎉 All verification checks passed successfully!"
  exit 0
else
  echo "❌ Some verification checks failed."
  exit 1
fi
