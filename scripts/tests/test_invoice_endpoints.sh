#!/bin/bash

# Next-Gen Accounting Microservices Platform - Invoice Service API Test Script
# Tests all Invoice Service REST endpoints via the API Gateway.

set -e

GATEWAY_URL="http://localhost:8080"
RAND_SUFFIX=$RANDOM
EMAIL="test-invoice-tenant-${RAND_SUFFIX}@example.com"
PASSWORD="securepassword123"
ORG_NAME="Invoice Test Org ${RAND_SUFFIX}"
CUSTOMER_ID="8f830d6b-3511-420a-8bfb-bba5be351b6a" # Random dummy customer UUID

echo "=========================================================="
echo "Starting Invoice Service Endpoints Test"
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

# 2. Seed default accounts (required for ledger mapping checks)
print_sep
echo "2. Seeding default accounts..."
SEED_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/accounts/seed" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{}")

echo "✅ Default accounts seeded."

# 3. Retrieve Cash (1000) and Sales Revenue (4000) Account IDs
print_sep
echo "3. Fetching account IDs for ledger mapping..."
ACCOUNTS_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/accounts" \
  -H "Authorization: Bearer ${TOKEN}")

CASH_ACC_ID=$(echo "${ACCOUNTS_RESP}" | jq -r '.accounts[] | select(.code == "1000") | .id')
REVENUE_ACC_ID=$(echo "${ACCOUNTS_RESP}" | jq -r '.accounts[] | select(.code == "4000") | .id')

if [ -z "${CASH_ACC_ID}" ] || [ "${CASH_ACC_ID}" == "null" ] || [ -z "${REVENUE_ACC_ID}" ] || [ "${REVENUE_ACC_ID}" == "null" ]; then
  echo "❌ Cash or Revenue account not found in seeded list. Accounts: ${ACCOUNTS_RESP}"
  exit 1
fi
echo "👉 Cash Account ID: ${CASH_ACC_ID}"
echo "👉 Revenue Account ID: ${REVENUE_ACC_ID}"

# 4. Create Invoice (DRAFT)
print_sep
echo "4. Creating new invoice (Status: DRAFT)..."
CREATE_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/invoices" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"invoice\": {
      \"customerId\": \"${CUSTOMER_ID}\",
      \"status\": \"INVOICE_STATUS_DRAFT\",
      \"amount\": {
        \"amount\": 50000,
        \"currency\": \"USD\",
        \"scale\": 2
      },
      \"issueDate\": \"2026-07-14T00:00:00Z\",
      \"dueDate\": \"2026-07-28T00:00:00Z\",
      \"lines\": [
        {
          \"description\": \"Professional Consultation Services\",
          \"quantity\": 2.0,
          \"unitPrice\": {
            \"amount\": 25000,
            \"currency\": \"USD\",
            \"scale\": 2
          },
          \"amount\": {
            \"amount\": 50000,
            \"currency\": \"USD\",
            \"scale\": 2
          },
          \"accountId\": \"${REVENUE_ACC_ID}\"
        }
      ]
    }
  }")

INVOICE_ID=$(echo "${CREATE_RESP}" | jq -r '.invoice.id')
LINE_ID=$(echo "${CREATE_RESP}" | jq -r '.invoice.lines[0].id')
STATUS=$(echo "${CREATE_RESP}" | jq -r '.invoice.status')

if [ -z "${INVOICE_ID}" ] || [ "${INVOICE_ID}" == "null" ]; then
  echo "❌ Failed to create invoice. Response: ${CREATE_RESP}"
  exit 1
fi
echo "✅ Invoice created successfully. ID: ${INVOICE_ID}, Status: ${STATUS}"

# 5. Get invoice details
print_sep
echo "5. Retrieving invoice details by ID..."
GET_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/invoices/${INVOICE_ID}" \
  -H "Authorization: Bearer ${TOKEN}")

GET_STATUS=$(echo "${GET_RESP}" | jq -r '.invoice.status')
echo "✅ Retrieved invoice status: ${GET_STATUS}"

# 6. Update Invoice (Transition from DRAFT -> ISSUED)
print_sep
echo "6. Issuing invoice (DRAFT -> ISSUED)..."
UPDATE_RESP=$(curl -s -S -X PUT "${GATEWAY_URL}/api/v1/invoices/${INVOICE_ID}" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"invoice\": {
      \"id\": \"${INVOICE_ID}\",
      \"orgId\": \"${ORG_ID}\",
      \"customerId\": \"${CUSTOMER_ID}\",
      \"status\": \"INVOICE_STATUS_ISSUED\",
      \"amount\": {
        \"amount\": 50000,
        \"currency\": \"USD\",
        \"scale\": 2
      },
      \"issueDate\": \"2026-07-14T00:00:00Z\",
      \"dueDate\": \"2026-07-28T00:00:00Z\",
      \"lines\": [
        {
          \"id\": \"${LINE_ID}\",
          \"invoiceId\": \"${INVOICE_ID}\",
          \"description\": \"Professional Consultation Services\",
          \"quantity\": 2.0,
          \"unitPrice\": {
            \"amount\": 25000,
            \"currency\": \"USD\",
            \"scale\": 2
          },
          \"amount\": {
            \"amount\": 50000,
            \"currency\": \"USD\",
            \"scale\": 2
          },
          \"accountId\": \"${REVENUE_ACC_ID}\"
        }
      ]
    }
  }")

NEW_STATUS=$(echo "${UPDATE_RESP}" | jq -r '.invoice.status')
echo "✅ Updated invoice status: ${NEW_STATUS}"
if [ "${NEW_STATUS}" != "INVOICE_STATUS_ISSUED" ]; then
  echo "❌ Expected INVOICE_STATUS_ISSUED but got ${NEW_STATUS}. Response: ${UPDATE_RESP}"
  exit 1
fi

# 7. Record Invoice Payment (ISSUED -> PAID)
print_sep
echo "7. Recording invoice payment (Full payment)..."
PAY_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/invoices/${INVOICE_ID}/pay" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"paymentAmount\": {
      \"amount\": 50000,
      \"currency\": \"USD\",
      \"scale\": 2
    },
    \"paymentDate\": \"2026-07-15T00:00:00Z\",
    \"cashAccountId\": \"${CASH_ACC_ID}\"
  }")

PAID_STATUS=$(echo "${PAY_RESP}" | jq -r '.invoice.status')
JE_ID=$(echo "${PAY_RESP}" | jq -r '.journalEntryId')
echo "✅ Payment recorded. New Invoice Status: ${PAID_STATUS}"
echo "👉 Created Journal Entry ID: ${JE_ID}"
if [ "${PAID_STATUS}" != "INVOICE_STATUS_PAID" ]; then
  echo "❌ Expected INVOICE_STATUS_PAID but got ${PAID_STATUS}. Response: ${PAY_RESP}"
  exit 1
fi

# 8. List all invoices
print_sep
echo "8. Listing all invoices..."
LIST_INVS_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/invoices" \
  -H "Authorization: Bearer ${TOKEN}")

INV_COUNT=$(echo "${LIST_INVS_RESP}" | jq '.invoices | length')
echo "✅ Retrieved ${INV_COUNT} invoices from list endpoint."

print_sep
echo "🎉 SUCCESS: All Invoice Service REST endpoints tested successfully!"
echo "=========================================================="
