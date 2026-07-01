package domain

import (
	"testing"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func TestValidateCurrencyAndScale(t *testing.T) {
	tests := []struct {
		name      string
		balances  []AccountBalance
		expectErr bool
	}{
		{
			name: "matching currency and scale",
			balances: []AccountBalance{
				{DirectDebit: 100, Currency: "USD", Scale: 2},
				{DirectCredit: 100, Currency: "USD", Scale: 2},
			},
			expectErr: false,
		},
		{
			name: "mismatched currency",
			balances: []AccountBalance{
				{DirectDebit: 100, Currency: "USD", Scale: 2},
				{DirectCredit: 100, Currency: "EUR", Scale: 2},
			},
			expectErr: true,
		},
		{
			name: "mismatched scale",
			balances: []AccountBalance{
				{DirectDebit: 100, Currency: "USD", Scale: 2},
				{DirectCredit: 100, Currency: "USD", Scale: 4},
			},
			expectErr: true,
		},
		{
			name:      "empty balances",
			balances:  []AccountBalance{},
			expectErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := validateCurrencyAndScale(tc.balances)
			if (err != nil) != tc.expectErr {
				t.Fatalf("expected error: %v, got: %v", tc.expectErr, err)
			}
		})
	}
}

func TestBuildTrialBalance(t *testing.T) {
	engine := NewTreeRollupEngine()
	balances := []AccountBalance{
		{AccountID: "1000", Code: "1000", Name: "Cash", Type: pb.AccountType_ACCOUNT_TYPE_ASSET, DirectDebit: 1500, DirectCredit: 500, Currency: "USD", Scale: 2},
		{AccountID: "2000", Code: "2000", Name: "Accounts Payable", Type: pb.AccountType_ACCOUNT_TYPE_LIABILITY, DirectDebit: 200, DirectCredit: 1200, Currency: "USD", Scale: 2},
	}

	report, err := engine.BuildTrialBalance(balances)
	if err != nil {
		t.Fatalf("BuildTrialBalance failed: %v", err)
	}

	if report.TotalDebit.Amount != 1700 {
		t.Errorf("expected total debit 1700, got %d", report.TotalDebit.Amount)
	}
	if report.TotalCredit.Amount != 1700 {
		t.Errorf("expected total credit 1700, got %d", report.TotalCredit.Amount)
	}
}

func TestTreeRollupLogicAndAccountingEquation(t *testing.T) {
	engine := NewTreeRollupEngine()

	// Construct 5 level deep hierarchy
	// Level 1: Assets (Code: "1000")
	// Level 2: Current Assets (Code: "1100")
	// Level 3: Cash & Equivalents (Code: "1110")
	// Level 4: Bank Accounts (Code: "1111")
	// Level 5: Checking Account X (Code: "11111")
	balances := []AccountBalance{
		// Assets hierarchy
		{AccountID: "a1", Code: "1000", Name: "Assets Parent", Type: pb.AccountType_ACCOUNT_TYPE_ASSET, ParentID: "", Currency: "USD", Scale: 2},
		{AccountID: "a2", Code: "1100", Name: "Current Assets", Type: pb.AccountType_ACCOUNT_TYPE_ASSET, ParentID: "a1", Currency: "USD", Scale: 2},
		{AccountID: "a3", Code: "1110", Name: "Cash & Equivalents", Type: pb.AccountType_ACCOUNT_TYPE_ASSET, ParentID: "a2", Currency: "USD", Scale: 2},
		{AccountID: "a4", Code: "1111", Name: "Bank Accounts", Type: pb.AccountType_ACCOUNT_TYPE_ASSET, ParentID: "a3", Currency: "USD", Scale: 2},
		{AccountID: "a5", Code: "11111", Name: "Checking Account X", Type: pb.AccountType_ACCOUNT_TYPE_ASSET, ParentID: "a4", DirectDebit: 1000, DirectCredit: 200, Currency: "USD", Scale: 2}, // Net: 800

		// Liabilities hierarchy
		{AccountID: "l1", Code: "2000", Name: "Liabilities Parent", Type: pb.AccountType_ACCOUNT_TYPE_LIABILITY, ParentID: "", DirectDebit: 100, DirectCredit: 400, Currency: "USD", Scale: 2}, // Net: 300

		// Equity hierarchy
		{AccountID: "eq1", Code: "3000", Name: "Equity Parent", Type: pb.AccountType_ACCOUNT_TYPE_EQUITY, ParentID: "", DirectDebit: 0, DirectCredit: 300, Currency: "USD", Scale: 2}, // Net: 300

		// Revenue
		{AccountID: "rev1", Code: "4000", Name: "Sales Revenue", Type: pb.AccountType_ACCOUNT_TYPE_REVENUE, ParentID: "", DirectDebit: 0, DirectCredit: 500, Currency: "USD", Scale: 2}, // Net: 500

		// Expense
		{AccountID: "exp1", Code: "5000", Name: "Rent Expense", Type: pb.AccountType_ACCOUNT_TYPE_EXPENSE, ParentID: "", DirectDebit: 300, DirectCredit: 0, Currency: "USD", Scale: 2}, // Net: 300
	}

	// Net Income = Revenue (500) - Expense (300) = 200
	// Retained Earnings (virtual) injected: 200
	// Total Equity = Equity Parent (300) + Retained Earnings (200) = 500
	// Liabilities = 300
	// Liabilities + Equity = 800
	// Assets = 800
	// Assets (800) = Liabilities (300) + Equity (500) -> Equation holds!

	bsReport, err := engine.BuildBalanceSheet(balances, time.Now())
	if err != nil {
		t.Fatalf("BuildBalanceSheet failed: %v", err)
	}

	if bsReport.Assets.Balance.Amount != 800 {
		t.Errorf("expected assets balance 800, got %d", bsReport.Assets.Balance.Amount)
	}
	if bsReport.Liabilities.Balance.Amount != 300 {
		t.Errorf("expected liabilities balance 300, got %d", bsReport.Liabilities.Balance.Amount)
	}
	if bsReport.Equity.Balance.Amount != 500 {
		t.Errorf("expected equity balance 500, got %d", bsReport.Equity.Balance.Amount)
	}
	if bsReport.NetAssets.Amount != 500 {
		t.Errorf("expected net assets 500, got %d", bsReport.NetAssets.Amount)
	}

	// Verify NetAssets == Equity
	if bsReport.NetAssets.Amount != bsReport.Equity.Balance.Amount {
		t.Errorf("Accounting equation violated: NetAssets (%d) != Equity (%d)", bsReport.NetAssets.Amount, bsReport.Equity.Balance.Amount)
	}

	// Verify checking account X rolled up correctly in Assets children
	var getCheckingNode func(node *pb.FinancialNode) *pb.FinancialNode
	getCheckingNode = func(node *pb.FinancialNode) *pb.FinancialNode {
		if node.AccountCode == "11111" {
			return node
		}
		for _, child := range node.Children {
			if res := getCheckingNode(child); res != nil {
				return res
			}
		}
		return nil
	}

	checkingNode := getCheckingNode(bsReport.Assets)
	if checkingNode == nil {
		t.Fatal("Checking Account X node not found in Assets hierarchy")
	}
	if checkingNode.Balance.Amount != 800 {
		t.Errorf("expected checking account balance 800, got %d", checkingNode.Balance.Amount)
	}
}
