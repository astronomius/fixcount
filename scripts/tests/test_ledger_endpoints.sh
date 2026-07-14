#!/bin/bash

# Next-Gen Accounting Microservices Platform - Ledger Service API Test Script
# Tests all Ledger Service REST endpoints via the API Gateway.

set -e

GATEWAY_URL="http://localhost:8080"
RAND_SUFFIX=$RANDOM
EMAIL="test-ledger-tenant-${RAND_SUFFIX}@example.com"
PASSWORD="securepassword123"
ORG_NAME="Ledger Test Org ${RAND_SUFFIX}"

echo "=========================================================="
echo "Starting Ledger Service Endpoints Test"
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

# 2. Seed default accounts (required for ledger account checks)
print_sep
echo "2. Seeding default accounts..."
SEED_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/accounts/seed" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{}")

echo "✅ Default accounts seeded."

# 3. Retrieve Cash (1000) and Accounts Receivable (1200) Account IDs
print_sep
echo "3. Fetching account IDs for double-entry lines..."
ACCOUNTS_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/accounts" \
  -H "Authorization: Bearer ${TOKEN}")

CASH_ACC_ID=$(echo "${ACCOUNTS_RESP}" | jq -r '.accounts[] | select(.code == "1000") | .id')
AR_ACC_ID=$(echo "${ACCOUNTS_RESP}" | jq -r '.accounts[] | select(.code == "1200") | .id')

if [ -z "${CASH_ACC_ID}" ] || [ "${CASH_ACC_ID}" == "null" ] || \
   [ -z "${AR_ACC_ID}" ] || [ "${AR_ACC_ID}" == "null" ]; then
  echo "❌ Required accounts (1000/1200) not found in seeded list. Accounts: ${ACCOUNTS_RESP}"
  exit 1
fi
echo "👉 Cash Account ID: ${CASH_ACC_ID}"
echo "👉 Accounts Receivable ID: ${AR_ACC_ID}"

# 4. Create Journal Entry (Balanced debit & credit)
print_sep
echo "4. Creating balanced journal entry..."
CREATE_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/ledger/entries" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"entry\": {
      \"date\": \"2026-07-14T00:00:00Z\",
      \"memo\": \"Test Double-Entry Ingestion\",
      \"lines\": [
        {
          \"accountId\": \"${CASH_ACC_ID}\",
          \"debit\": {
            \"amount\": 30000,
            \"currency\": \"USD\",
            \"scale\": 2
          }
        },
        {
          \"accountId\": \"${AR_ACC_ID}\",
          \"credit\": {
            \"amount\": 30000,
            \"currency\": \"USD\",
            \"scale\": 2
          }
        }
      ]
    }
  }")

ENTRY_ID=$(echo "${CREATE_RESP}" | jq -r '.entry.id')
MEMO=$(echo "${CREATE_RESP}" | jq -r '.entry.memo')

if [ -z "${ENTRY_ID}" ] || [ "${ENTRY_ID}" == "null" ]; then
  echo "❌ Failed to create journal entry. Response: ${CREATE_RESP}"
  exit 1
fi
echo "✅ Journal entry created successfully. ID: ${ENTRY_ID}, Memo: ${MEMO}"

# 5. Watch Journal Entries (Stream)
print_sep
echo "5. Watching journal entries stream (capturing first few seconds)..."
# We run curl with --max-time to allow it to receive the stream and close after 3 seconds.
# This should stream back the entry we just created.
STREAM_RESP=$(curl -s -S --max-time 3 -X GET "${GATEWAY_URL}/api/v1/ledger/entries?context.org_id=${ORG_ID}" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "x-service-token: preshared-service-replications-token-auth") || true

echo "✅ Stream connection closed after timeout."
echo "👉 Stream Content Snippet (first 400 chars):"
echo "${STREAM_RESP}" | head -c 400
echo -e "\n"

# Verify that the created entry ID exists in the stream response
if echo "${STREAM_RESP}" | grep -q "${ENTRY_ID}"; then
  echo "✅ Verified: The created entry ID was found in the watch stream!"
else
  echo "❌ Created entry ID ${ENTRY_ID} not found in stream response: ${STREAM_RESP}"
  exit 1
fi

print_sep
echo "🎉 SUCCESS: All Ledger Service REST endpoints tested successfully!"
echo "=========================================================="
