#!/bin/bash

# Next-Gen Accounting Microservices Platform - Account Service API Test Script
# Registers a test tenant, obtains a JWT token, and tests all Account Service endpoints.

set -e

GATEWAY_URL="http://localhost:8080"
RAND_SUFFIX=$RANDOM
EMAIL="test-tenant-${RAND_SUFFIX}@example.com"
PASSWORD="securepassword123"
ORG_NAME="Test Org ${RAND_SUFFIX}"

echo "=========================================================="
echo "Starting Account Service Endpoints Test"
echo "Tenant Email: ${EMAIL}"
echo "=========================================================="

# Helper: print separator
print_sep() {
    echo -e "\n----------------------------------------------------------"
}

# 1. Register new tenant
print_sep
echo "1. Registering new tenant to obtain JWT token..."
REG_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/auth/register" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"${EMAIL}\",\"password\":\"${PASSWORD}\",\"org_name\":\"${ORG_NAME}\"}")

TOKEN=$(echo "${REG_RESP}" | jq -r '.token')
ORG_ID=$(echo "${REG_RESP}" | jq -r '.orgId')

if [ -z "${TOKEN}" ] || [ "${TOKEN}" == "null" ]; then
  echo "❌ Registration failed. Response: ${REG_RESP}"
  exit 1
fi
echo "✅ Registered. Org ID: ${ORG_ID}"

# 2. Seed default accounts
print_sep
echo "2. Seeding default IFRS accounts..."
SEED_RESP=$(curl -s -S -i -X POST "${GATEWAY_URL}/api/v1/accounts/seed" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{}")

echo "${SEED_RESP}" | head -n 1
if ! echo "${SEED_RESP}" | grep -q "200 OK"; then
  echo "❌ Seeding failed. Response:"
  echo "${SEED_RESP}"
  exit 1
fi
echo "✅ Default accounts seeded successfully."

# 3. List accounts
print_sep
echo "3. Listing all accounts for this tenant..."
LIST_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/accounts" \
  -H "Authorization: Bearer ${TOKEN}")

COUNT=$(echo "${LIST_RESP}" | jq '.accounts | length')
echo "✅ Retrieved ${COUNT} accounts."

# Find parent account ID (e.g. Accounts Receivable, code 1200)
PARENT_ID=$(echo "${LIST_RESP}" | jq -r '.accounts[] | select(.code == "1200") | .id')
if [ -z "${PARENT_ID}" ] || [ "${PARENT_ID}" == "null" ]; then
  echo "❌ Could not find parent account with code 1200. Accounts: ${LIST_RESP}"
  exit 1
fi
echo "👉 Found parent account (Accounts Receivable) with ID: ${PARENT_ID}"

# 4. Create child account
print_sep
echo "4. Creating new child account under parent..."
CREATE_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/accounts" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"account\": {
      \"code\": \"1220\",
      \"name\": \"Test Child Account\",
      \"type\": \"ACCOUNT_TYPE_ASSET\",
      \"parentId\": \"${PARENT_ID}\"
    }
  }")

ACCOUNT_ID=$(echo "${CREATE_RESP}" | jq -r '.account.id')
if [ -z "${ACCOUNT_ID}" ] || [ "${ACCOUNT_ID}" == "null" ]; then
  echo "❌ Create account failed. Response: ${CREATE_RESP}"
  exit 1
fi
echo "✅ Created account successfully. New ID: ${ACCOUNT_ID}"

# 5. Get created account
print_sep
echo "5. Retrieving created account by ID..."
GET_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/accounts/${ACCOUNT_ID}" \
  -H "Authorization: Bearer ${TOKEN}")

RETRIEVED_NAME=$(echo "${GET_RESP}" | jq -r '.account.name')
echo "✅ Retrieved account. Name: ${RETRIEVED_NAME}"
if [ "${RETRIEVED_NAME}" != "Test Child Account" ]; then
  echo "❌ Name mismatch! Expected 'Test Child Account', got '${RETRIEVED_NAME}'"
  exit 1
fi

# 6. Update account
print_sep
echo "6. Updating account name..."
UPDATE_RESP=$(curl -s -S -X PUT "${GATEWAY_URL}/api/v1/accounts/${ACCOUNT_ID}" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"account\": {
      \"id\": \"${ACCOUNT_ID}\",
      \"orgId\": \"${ORG_ID}\",
      \"code\": \"1220\",
      \"name\": \"Test Child Account - Updated Name\",
      \"type\": \"ACCOUNT_TYPE_ASSET\",
      \"parentId\": \"${PARENT_ID}\"
    }
  }")

UPDATED_NAME=$(echo "${UPDATE_RESP}" | jq -r '.account.name')
echo "✅ Updated. New name in response: ${UPDATED_NAME}"
if [ "${UPDATED_NAME}" != "Test Child Account - Updated Name" ]; then
  echo "❌ Update name check failed. Response: ${UPDATE_RESP}"
  exit 1
fi

# Verify via GET
VERIFY_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/accounts/${ACCOUNT_ID}" \
  -H "Authorization: Bearer ${TOKEN}")
VERIFIED_NAME=$(echo "${VERIFY_RESP}" | jq -r '.account.name')
echo "👉 Verified name via GET: ${VERIFIED_NAME}"
if [ "${VERIFIED_NAME}" != "Test Child Account - Updated Name" ]; then
  echo "❌ Verification GET returned incorrect name: ${VERIFIED_NAME}"
  exit 1
fi

# 7. Delete account
print_sep
echo "7. Deleting account..."
DELETE_RESP=$(curl -s -S -i -X DELETE "${GATEWAY_URL}/api/v1/accounts/${ACCOUNT_ID}" \
  -H "Authorization: Bearer ${TOKEN}")

echo "${DELETE_RESP}" | head -n 1
if ! echo "${DELETE_RESP}" | grep -q "200 OK"; then
  echo "❌ Deletion failed. Response:"
  echo "${DELETE_RESP}"
  exit 1
fi
echo "✅ Deleted successfully."

# 8. Verify deletion (GET should fail with 404)
print_sep
echo "8. Verifying account deletion (should return 404)..."
GET_FAIL_RESP=$(curl -s -S -i -X GET "${GATEWAY_URL}/api/v1/accounts/${ACCOUNT_ID}" \
  -H "Authorization: Bearer ${TOKEN}")

echo "${GET_FAIL_RESP}" | head -n 1
if ! echo "${GET_FAIL_RESP}" | grep -q "404 Not Found"; then
  echo "❌ Expected 404 Not Found, but got:"
  echo "${GET_FAIL_RESP}"
  exit 1
fi
echo "✅ Deletion verified. GET returned 404 Not Found."

print_sep
echo "🎉 SUCCESS: All Account Service REST endpoints tested successfully!"
echo "=========================================================="
