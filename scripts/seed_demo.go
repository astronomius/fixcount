package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"
)

const gatewayURL = "http://127.0.0.1:8080"

type Money struct {
	Amount   interface{} `json:"amount,omitempty"` // string or number in JSON
	Currency string      `json:"currency,omitempty"`
	Scale    int32       `json:"scale,omitempty"`
}

type Account struct {
	Id       string `json:"id,omitempty"`
	Code     string `json:"code,omitempty"`
	Name     string `json:"name,omitempty"`
	Type     string `json:"type,omitempty"`
	ParentId string `json:"parentId,omitempty"`
}

type InvoiceLine struct {
	Description string `json:"description"`
	Quantity    float64`json:"quantity"`
	UnitPrice   Money  `json:"unitPrice"`
	Amount      Money  `json:"amount"`
	AccountId   string `json:"accountId"`
}

type Invoice struct {
	Id         string        `json:"id,omitempty"`
	CustomerId string        `json:"customerId"`
	Amount     Money         `json:"amount"`
	Lines      []InvoiceLine `json:"lines"`
}

type BillLine struct {
	Description string `json:"description"`
	Quantity    float64`json:"quantity"`
	UnitPrice   Money  `json:"unitPrice"`
	Amount      Money  `json:"amount"`
	AccountId   string `json:"accountId"`
}

type Bill struct {
	Id       string     `json:"id,omitempty"`
	VendorId string     `json:"vendorId"`
	Amount   Money      `json:"amount"`
	Lines    []BillLine `json:"lines"`
}

type TrialBalanceItem struct {
	AccountCode  string `json:"accountCode"`
	AccountName  string `json:"accountName"`
	DebitAmount  Money  `json:"debitAmount"`
	CreditAmount Money  `json:"creditAmount"`
}

type TrialBalance struct {
	Items       []TrialBalanceItem `json:"items"`
	TotalDebit  Money              `json:"totalDebit"`
	TotalCredit Money              `json:"totalCredit"`
}

type FinancialNode struct {
	AccountCode string          `json:"accountCode"`
	AccountName string          `json:"accountName"`
	Balance     Money           `json:"balance"`
	Children    []FinancialNode `json:"children"`
}

type BalanceSheet struct {
	Assets      FinancialNode `json:"assets"`
	Liabilities FinancialNode `json:"liabilities"`
	Equity      FinancialNode `json:"equity"`
	NetAssets   Money         `json:"netAssets"`
}

type IncomeStatement struct {
	Revenue   FinancialNode `json:"revenue"`
	Expense   FinancialNode `json:"expense"`
	NetIncome Money         `json:"netIncome"`
}

func getMoneyUnits(m Money) int64 {
	if m.Amount == nil {
		return 0
	}
	switch v := m.Amount.(type) {
	case string:
		u, _ := strconv.ParseInt(v, 10, 64)
		return u
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	default:
		return 0
	}
}

func sendRequest(method, path string, token string, body interface{}, responseObj interface{}) (int, error) {
	var bodyReader io.Reader
	if body != nil {
		jsonBytes, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		bodyReader = bytes.NewReader(jsonBytes)
	}

	req, err := http.NewRequest(method, gatewayURL+path, bodyReader)
	if err != nil {
		return 0, err
	}

	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}

	if resp.StatusCode >= 400 {
		return resp.StatusCode, fmt.Errorf("HTTP error %d: %s", resp.StatusCode, string(respBytes))
	}

	if responseObj != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, responseObj); err != nil {
			return resp.StatusCode, fmt.Errorf("failed to unmarshal JSON: %w (raw response: %s)", err, string(respBytes))
		}
	}

	return resp.StatusCode, nil
}

func main() {
	fmt.Println("🚀 Initializing E2E Multi-Tenant Seeder program...")

	// 1. Setup Tenant Alpha
	fmt.Println("\n--- [Tenant Alpha Setup] ---")
	var alphaAuth struct {
		Token    string `json:"token"`
		OrgId    string `json:"orgId"`
		OrgIdOld string `json:"org_id"`
	}
	_, err := sendRequest("POST", "/api/v1/auth/register", "", map[string]string{
		"email":    "alpha@company.com",
		"password": "supersecretpassword123",
		"org_name": "Alpha Corp",
	}, &alphaAuth)
	if err != nil {
		fmt.Printf("❌ Failed to register Alpha tenant: %v\n", err)
		os.Exit(1)
	}
	alphaOrgID := alphaAuth.OrgId
	if alphaOrgID == "" {
		alphaOrgID = alphaAuth.OrgIdOld
	}
	fmt.Printf("✅ Tenant Alpha registered successfully. OrgId: %s\n", alphaOrgID)

	// Seed Alpha Accounts. Body is empty since interceptor injects Context.
	_, err = sendRequest("POST", "/api/v1/accounts/seed", alphaAuth.Token, map[string]interface{}{}, nil)
	if err != nil {
		fmt.Printf("❌ Failed to seed Alpha accounts: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ Tenant Alpha accounts seeded.")

	// Retrieve Alpha Accounts List to resolve IDs
	var accountsResp struct {
		Accounts []Account `json:"accounts"`
	}
	_, err = sendRequest("GET", "/api/v1/accounts", alphaAuth.Token, nil, &accountsResp)
	if err != nil {
		fmt.Printf("❌ Failed to fetch Alpha accounts: %v\n", err)
		os.Exit(1)
	}
	alphaAccounts := accountsResp.Accounts

	var revenueAcc, expenseAcc, cashAcc, arAcc, apAcc string
	for _, acc := range alphaAccounts {
		switch acc.Code {
		case "4000":
			revenueAcc = acc.Id
		case "5200":
			expenseAcc = acc.Id
		case "1000":
			cashAcc = acc.Id
		case "1200":
			arAcc = acc.Id
		case "2000":
			apAcc = acc.Id
		}
	}

	if revenueAcc == "" || expenseAcc == "" || cashAcc == "" || arAcc == "" || apAcc == "" {
		fmt.Println("❌ Could not map IFRS account references.")
		os.Exit(1)
	}

	// 2. Record Alpha Transactions
	fmt.Println("\n--- [Tenant Alpha Transactions Recording] ---")
	
	// Create Invoice: $10,000. Body maps directly to Invoice fields since body: "invoice".
	var invoiceWrapper struct {
		Invoice Invoice `json:"invoice"`
	}
	_, err = sendRequest("POST", "/api/v1/invoices", alphaAuth.Token, map[string]interface{}{
		"customerId": "11111111-1111-1111-1111-111111111111",
		"amount":     map[string]interface{}{"amount": 10000, "currency": "USD", "scale": 2},
		"status":     "INVOICE_STATUS_ISSUED",
		"issueDate":   "2026-07-09T00:00:00Z",
		"dueDate":     "2026-07-16T00:00:00Z",
		"lines": []map[string]interface{}{
			{
				"description": "Consulting Services",
				"quantity":    1,
				"unitPrice":   map[string]interface{}{"amount": 10000, "currency": "USD", "scale": 2},
				"amount":      map[string]interface{}{"amount": 10000, "currency": "USD", "scale": 2},
				"accountId":   revenueAcc,
			},
		},
	}, &invoiceWrapper)
	if err != nil {
		fmt.Printf("❌ Failed to create Alpha invoice: %v\n", err)
		os.Exit(1)
	}
	invoiceResp := invoiceWrapper.Invoice
	fmt.Printf("✅ Invoice issued: ID=%s, Amount=$10,000.00\n", invoiceResp.Id)

	// Record Invoice Payment: $6,000. Body is PayInvoiceRequest since body: "*".
	_, err = sendRequest("POST", "/api/v1/invoices/"+invoiceResp.Id+"/pay", alphaAuth.Token, map[string]interface{}{
		"paymentAmount": map[string]interface{}{"amount": 6000, "currency": "USD", "scale": 2},
		"paymentDate":   "2026-07-09T00:00:00Z",
		"cashAccountId": cashAcc,
	}, nil)
	if err != nil {
		fmt.Printf("❌ Failed to pay Alpha invoice: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ Invoice payment received: $6,000.00")

	// Create Bill: $3,000. Body maps directly to Bill fields since body: "bill".
	var billWrapper struct {
		Bill Bill `json:"bill"`
	}
	_, err = sendRequest("POST", "/api/v1/bills", alphaAuth.Token, map[string]interface{}{
		"vendorId": "22222222-2222-2222-2222-222222222222",
		"amount":   map[string]interface{}{"amount": 3000, "currency": "USD", "scale": 2},
		"status":   "BILL_STATUS_OPEN",
		"billDate": "2026-07-09T00:00:00Z",
		"dueDate":  "2026-07-16T00:00:00Z",
		"lines": []map[string]interface{}{
			{
				"description": "Office Supplies",
				"quantity":    1,
				"unitPrice":   map[string]interface{}{"amount": 3000, "currency": "USD", "scale": 2},
				"amount":      map[string]interface{}{"amount": 3000, "currency": "USD", "scale": 2},
				"accountId":   expenseAcc,
			},
		},
	}, &billWrapper)
	if err != nil {
		fmt.Printf("❌ Failed to record Alpha bill: %v\n", err)
		os.Exit(1)
	}
	billResp := billWrapper.Bill
	fmt.Printf("✅ Bill recorded: ID=%s, Amount=$3,000.00\n", billResp.Id)

	// Pay Bill: $3,000. Body is PayBillRequest since body: "*".
	_, err = sendRequest("POST", "/api/v1/bills/"+billResp.Id+"/pay", alphaAuth.Token, map[string]interface{}{
		"paymentAmount": map[string]interface{}{"amount": 3000, "currency": "USD", "scale": 2},
		"paymentDate":   "2026-07-09T00:00:00Z",
		"cashAccountId": cashAcc,
	}, nil)
	if err != nil {
		fmt.Printf("❌ Failed to pay Alpha bill: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ Bill paid: $3,000.00")

	// 3. Setup Tenant Beta
	fmt.Println("\n--- [Tenant Beta Setup] ---")
	var betaAuth struct {
		Token    string `json:"token"`
		OrgId    string `json:"orgId"`
		OrgIdOld string `json:"org_id"`
	}
	_, err = sendRequest("POST", "/api/v1/auth/register", "", map[string]string{
		"email":    "beta@company.com",
		"password": "supersecretpassword456",
		"org_name": "Beta Inc",
	}, &betaAuth)
	if err != nil {
		fmt.Printf("❌ Failed to register Beta tenant: %v\n", err)
		os.Exit(1)
	}
	betaOrgID := betaAuth.OrgId
	if betaOrgID == "" {
		betaOrgID = betaAuth.OrgIdOld
	}
	fmt.Printf("✅ Tenant Beta registered successfully. OrgId: %s\n", betaOrgID)

	// Seed Beta Accounts
	_, err = sendRequest("POST", "/api/v1/accounts/seed", betaAuth.Token, map[string]interface{}{}, nil)
	if err != nil {
		fmt.Printf("❌ Failed to seed Beta accounts: %v\n", err)
		os.Exit(1)
	}

	// Retrieve Beta Accounts List to resolve IDs
	var betaAccountsResp struct {
		Accounts []Account `json:"accounts"`
	}
	_, err = sendRequest("GET", "/api/v1/accounts", betaAuth.Token, nil, &betaAccountsResp)
	if err != nil {
		fmt.Printf("❌ Failed to fetch Beta accounts: %v\n", err)
		os.Exit(1)
	}
	betaAccounts := betaAccountsResp.Accounts

	var betaRevenueAcc, betaCashAcc string
	for _, acc := range betaAccounts {
		switch acc.Code {
		case "4000":
			betaRevenueAcc = acc.Id
		case "1000":
			betaCashAcc = acc.Id
		}
	}

	// 4. Record Beta Transactions
	fmt.Println("\n--- [Tenant Beta Transactions Recording] ---")
	
	// Create Invoice: $20,000
	var betaInvoiceWrapper struct {
		Invoice Invoice `json:"invoice"`
	}
	_, err = sendRequest("POST", "/api/v1/invoices", betaAuth.Token, map[string]interface{}{
		"customerId": "33333333-3333-3333-3333-333333333333",
		"amount":     map[string]interface{}{"amount": 20000, "currency": "USD", "scale": 2},
		"status":     "INVOICE_STATUS_ISSUED",
		"issueDate":   "2026-07-09T00:00:00Z",
		"dueDate":     "2026-07-16T00:00:00Z",
		"lines": []map[string]interface{}{
			{
				"description": "Software Licenses",
				"quantity":    1,
				"unitPrice":   map[string]interface{}{"amount": 20000, "currency": "USD", "scale": 2},
				"amount":      map[string]interface{}{"amount": 20000, "currency": "USD", "scale": 2},
				"accountId":   betaRevenueAcc,
			},
		},
	}, &betaInvoiceWrapper)
	if err != nil {
		fmt.Printf("❌ Failed to create Beta invoice: %v\n", err)
		os.Exit(1)
	}
	betaInvoiceResp := betaInvoiceWrapper.Invoice
	fmt.Printf("✅ Invoice issued: ID=%s, Amount=$20,000.00\n", betaInvoiceResp.Id)

	// Record Invoice Payment: $20,000
	_, err = sendRequest("POST", "/api/v1/invoices/"+betaInvoiceResp.Id+"/pay", betaAuth.Token, map[string]interface{}{
		"paymentAmount": map[string]interface{}{"amount": 20000, "currency": "USD", "scale": 2},
		"paymentDate":   "2026-07-09T00:00:00Z",
		"cashAccountId": betaCashAcc,
	}, nil)
	if err != nil {
		fmt.Printf("❌ Failed to pay Beta invoice: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ Invoice payment received: $20,000.00")

	// Sleep 2.5 seconds to let DuckDB background streams process and flush
	fmt.Println("\n⌛ Waiting for replication streams to sync to DuckDB read-models...")
	time.Sleep(2500 * time.Millisecond)

	// 5. Verification & Assertions
	fmt.Println("\n--- [E2E Reports Assertions Sweep] ---")

	// Query Alpha Reports
	var tbWrapper struct {
		Report TrialBalance `json:"report"`
	}
	_, err = sendRequest("GET", "/api/v1/reports/trial-balance", alphaAuth.Token, nil, &tbWrapper)
	if err != nil {
		fmt.Printf("❌ Failed to fetch Alpha Trial Balance: %v\n", err)
		os.Exit(1)
	}
	alphaTB := tbWrapper.Report

	debits := getMoneyUnits(alphaTB.TotalDebit)
	credits := getMoneyUnits(alphaTB.TotalCredit)

	fmt.Printf("📊 Alpha Trial Balance: Total Debits=$%d, Total Credits=$%d\n", debits, credits)
	if debits != 22000 || credits != 22000 {
		fmt.Printf("❌ Assert failed: Alpha Trial Balance is not balanced at $22,000. Got: DR=$%d CR=$%d\n", debits, credits)
		os.Exit(1)
	}
	fmt.Println("✅ Assert PASS: Alpha Trial Balance is balanced at $22,000.00")

	var bsWrapper struct {
		Report BalanceSheet `json:"report"`
	}
	_, err = sendRequest("GET", "/api/v1/reports/balance-sheet", alphaAuth.Token, nil, &bsWrapper)
	if err != nil {
		fmt.Printf("❌ Failed to fetch Alpha Balance Sheet: %v\n", err)
		os.Exit(1)
	}
	alphaBS := bsWrapper.Report

	cashBalance := getMoneyUnits(alphaBS.Assets.Children[0].Balance) // First asset child is 1000 - Cash
	netAssets := getMoneyUnits(alphaBS.NetAssets)

	fmt.Printf("📊 Alpha Balance Sheet: Cash Balance=$%d, Net Assets=$%d\n", cashBalance, netAssets)
	if cashBalance != 3000 || netAssets != 7000 {
		fmt.Printf("❌ Assert failed: Expected Alpha Cash=$3,000 Net Assets=$7,000. Got: Cash=$%d Assets=$%d\n", cashBalance, netAssets)
		os.Exit(1)
	}
	fmt.Println("✅ Assert PASS: Alpha Balance Sheet shows correct cash ($3,000) and net assets ($7,000)")

	var isWrapper struct {
		Report IncomeStatement `json:"report"`
	}
	_, err = sendRequest("GET", "/api/v1/reports/income-statement", alphaAuth.Token, nil, &isWrapper)
	if err != nil {
		fmt.Printf("❌ Failed to fetch Alpha Income Statement: %v\n", err)
		os.Exit(1)
	}
	alphaIS := isWrapper.Report

	netIncome := getMoneyUnits(alphaIS.NetIncome)
	fmt.Printf("📊 Alpha Income Statement: Net Income=$%d\n", netIncome)
	if netIncome != 7000 {
		fmt.Printf("❌ Assert failed: Expected Alpha Net Income=$7,000. Got: $%d\n", netIncome)
		os.Exit(1)
	}
	fmt.Println("✅ Assert PASS: Alpha Income Statement shows correct Net Income of $7,000.00")

	// 6. Tenant boundary RLS checks
	fmt.Println("\n--- [Tenant Boundaries RLS Check] ---")
	// Try fetching Alpha's accounts using Beta's token
	statusCode, err := sendRequest("GET", "/api/v1/accounts?context.orgId="+alphaOrgID, betaAuth.Token, nil, nil)
	if err == nil {
		fmt.Printf("❌ Security boundary failure: Beta JWT bypassed RLS check! Status code: %d\n", statusCode)
		os.Exit(1)
	}
	fmt.Printf("✅ Security check PASS: Beta JWT access denied on Alpha's assets (Result status code: %d)\n", statusCode)

	fmt.Println("\n=============================================")
	fmt.Println("🎉 ALL E2E INTEGRATION CHECKS COMPLETED SUCCESSFULLY!")
	fmt.Println("=============================================")
}
