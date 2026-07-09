#!/bin/bash
set -e

# Next-Gen Accounting Platform - Week 9 Verification Script
# Verifies frontend Next.js app builds cleanly without errors.

echo "============================================="
echo "Week 9 Verification Script"
echo "Project Root: $(pwd)"
echo "============================================="

echo ""
echo "--- Building frontend Next.js application ---"
cd frontend
npm run build
cd ..

echo ""
echo "============================================="
echo "🎉 Week 9 verification checks passed successfully!"
echo "============================================="
