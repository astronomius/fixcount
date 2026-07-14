#!/bin/bash

# Next-Gen Accounting Microservices Platform - Expense Service API Test Script
# Tests all Expense Service REST endpoints via the API Gateway.

set -e

GATEWAY_URL="http://localhost:8080"
RAND_SUFFIX=$RANDOM
EMAIL="test-expense-tenant-${RAND_SUFFIX}@example.com"
PASSWORD="securepassword123"
ORG_NAME="Expense Test Org ${RAND_SUFFIX}"
VENDOR_ID="9e9d6d56-0723-45a0-86c2-bbfe709b5a0a" # Random dummy vendor UUID

echo "=========================================================="
echo "Starting Expense Service Endpoints Test"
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

# 3. Retrieve Cash (1000), Accounts Payable (2000), and Rent Expense (5200) Account IDs
print_sep
echo "3. Fetching account IDs for ledger mapping..."
ACCOUNTS_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/accounts" \
  -H "Authorization: Bearer ${TOKEN}")

CASH_ACC_ID=$(echo "${ACCOUNTS_RESP}" | jq -r '.accounts[] | select(.code == "1000") | .id')
AP_ACC_ID=$(echo "${ACCOUNTS_RESP}" | jq -r '.accounts[] | select(.code == "2000") | .id')
EXPENSE_ACC_ID=$(echo "${ACCOUNTS_RESP}" | jq -r '.accounts[] | select(.code == "5200") | .id')

if [ -z "${CASH_ACC_ID}" ] || [ "${CASH_ACC_ID}" == "null" ] || \
   [ -z "${AP_ACC_ID}" ] || [ "${AP_ACC_ID}" == "null" ] || \
   [ -z "${EXPENSE_ACC_ID}" ] || [ "${EXPENSE_ACC_ID}" == "null" ]; then
  echo "❌ Required accounts (1000/2000/5200) not found in seeded list. Accounts: ${ACCOUNTS_RESP}"
  exit 1
fi
echo "👉 Cash Account ID: ${CASH_ACC_ID}"
echo "👉 Accounts Payable ID: ${AP_ACC_ID}"
echo "👉 Rent Expense Account ID: ${EXPENSE_ACC_ID}"

# 4. Create Bill (DRAFT)
print_sep
echo "4. Creating new vendor bill (Status: DRAFT)..."
CREATE_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/bills" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"bill\": {
      \"vendorId\": \"${VENDOR_ID}\",
      \"status\": \"BILL_STATUS_DRAFT\",
      \"amount\": {
        \"amount\": 120000,
        \"currency\": \"USD\",
        \"scale\": 2
      },
      \"billDate\": \"2026-07-14T00:00:00Z\",
      \"dueDate\": \"2026-07-28T00:00:00Z\",
      \"lines\": [
        {
          \"description\": \"Office Rent Payment\",
          \"quantity\": 1.0,
          \"unitPrice\": {
            \"amount\": 120000,
            \"currency\": \"USD\",
            \"scale\": 2
          },
          \"amount\": {
            \"amount\": 120000,
            \"currency\": \"USD\",
            \"scale\": 2
          },
          \"accountId\": \"${EXPENSE_ACC_ID}\"
        }
      ]
    }
  }")

BILL_ID=$(echo "${CREATE_RESP}" | jq -r '.bill.id')
LINE_ID=$(echo "${CREATE_RESP}" | jq -r '.bill.lines[0].id')
STATUS=$(echo "${CREATE_RESP}" | jq -r '.bill.status')

if [ -z "${BILL_ID}" ] || [ "${BILL_ID}" == "null" ]; then
  echo "❌ Failed to create bill. Response: ${CREATE_RESP}"
  exit 1
fi
echo "✅ Bill created successfully. ID: ${BILL_ID}, Status: ${STATUS}"

# 5. Get bill details
print_sep
echo "5. Retrieving bill details by ID..."
GET_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/bills/${BILL_ID}" \
  -H "Authorization: Bearer ${TOKEN}")

GET_STATUS=$(echo "${GET_RESP}" | jq -r '.bill.status')
echo "✅ Retrieved bill status: ${GET_STATUS}"

# 6. Update Bill (Transition from DRAFT -> OPEN)
print_sep
echo "6. Opening bill (DRAFT -> OPEN)..."
UPDATE_RESP=$(curl -s -S -X PUT "${GATEWAY_URL}/api/v1/bills/${BILL_ID}" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"bill\": {
      \"id\": \"${BILL_ID}\",
      \"orgId\": \"${ORG_ID}\",
      \"vendorId\": \"${VENDOR_ID}\",
      \"status\": \"BILL_STATUS_OPEN\",
      \"amount\": {
        \"amount\": 120000,
        \"currency\": \"USD\",
        \"scale\": 2
      },
      \"billDate\": \"2026-07-14T00:00:00Z\",
      \"dueDate\": \"2026-07-28T00:00:00Z\",
      \"lines\": [
        {
          \"id\": \"${LINE_ID}\",
          \"billId\": \"${BILL_ID}\",
          \"description\": \"Office Rent Payment\",
          \"quantity\": 1.0,
          \"unitPrice\": {
            \"amount\": 120000,
            \"currency\": \"USD\",
            \"scale\": 2
          },
          \"amount\": {
            \"amount\": 120000,
            \"currency\": \"USD\",
            \"scale\": 2
          },
          \"accountId\": \"${EXPENSE_ACC_ID}\"
        }
      ]
    }
  }")

NEW_STATUS=$(echo "${UPDATE_RESP}" | jq -r '.bill.status')
echo "✅ Updated bill status: ${NEW_STATUS}"
if [ "${NEW_STATUS}" != "BILL_STATUS_OPEN" ]; then
  echo "❌ Expected BILL_STATUS_OPEN but got ${NEW_STATUS}. Response: ${UPDATE_RESP}"
  exit 1
fi

# 7. Record Bill Payment (OPEN -> PAID)
print_sep
echo "7. Recording bill payment (Full payment)..."
PAY_RESP=$(curl -s -S -X POST "${GATEWAY_URL}/api/v1/bills/${BILL_ID}/pay" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${TOKEN}" \
  -d "{
    \"paymentAmount\": {
      \"amount\": 120000,
      \"currency\": \"USD\",
      \"scale\": 2
    },
    \"paymentDate\": \"2026-07-15T00:00:00Z\",
    \"cashAccountId\": \"${CASH_ACC_ID}\"
  }")

PAID_STATUS=$(echo "${PAY_RESP}" | jq -r '.bill.status')
JE_ID=$(echo "${PAY_RESP}" | jq -r '.journalEntryId')
echo "✅ Payment recorded. New Bill Status: ${PAID_STATUS}"
echo "👉 Created Journal Entry ID: ${JE_ID}"
if [ "${PAID_STATUS}" != "BILL_STATUS_PAID" ]; then
  echo "❌ Expected BILL_STATUS_PAID but got ${PAID_STATUS}. Response: ${PAY_RESP}"
  exit 1
fi

# 8. List all bills
print_sep
echo "8. Listing all bills..."
LIST_BILLS_RESP=$(curl -s -S -X GET "${GATEWAY_URL}/api/v1/bills" \
  -H "Authorization: Bearer ${TOKEN}")

BILL_COUNT=$(echo "${LIST_BILLS_RESP}" | jq '.bills | length')
echo "✅ Retrieved ${BILL_COUNT} bills from list endpoint."

print_sep
echo "🎉 SUCCESS: All Expense Service REST endpoints tested successfully!"
echo "=========================================================="
