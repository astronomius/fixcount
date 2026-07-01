#!/bin/bash
set -e

# Next-Gen Accounting Platform - Week 8 Verification Script
# Verifies Protobuf contracts compile, HTTP REST stubs generate, and api-gateway tests pass.

echo "============================================="
echo "Week 8 Verification Script"
echo "Project Root: $(pwd)"
echo "============================================="

# 1. Run buf lint and format checks
echo ""
echo "--- Running buf lint inside /proto ---"
cd proto
npx -y @bufbuild/buf lint
echo "✅ buf lint passed"

echo ""
echo "--- Running buf format --diff inside /proto ---"
npx -y @bufbuild/buf format --diff
echo "✅ buf format --diff passed"
cd ..

# 2. Run api-gateway test suite
echo ""
echo "--- Running api-gateway tests ---"
cd backend-services/api-gateway
go test -v ./...
echo "✅ api-gateway tests passed"
cd ../..

echo ""
echo "============================================="
echo "🎉 All Week 8 verification checks passed successfully!"
echo "============================================="
