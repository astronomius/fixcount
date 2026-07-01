package domain

import (
	"fmt"
	"sort"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// TreeRollupEngine defines operations to perform recursive rollup aggregations.
type TreeRollupEngine interface {
	// BuildTrialBalance compiles the flat balances list into debit/credit items.
	BuildTrialBalance(balances []AccountBalance) (*pb.TrialBalanceReport, error)

	// BuildBalanceSheet constructs the Assets, Liabilities, and Equity hierarchies,
	// dynamically injecting the calculated Net Income as Retained Earnings.
	BuildBalanceSheet(balances []AccountBalance, asOfDate time.Time) (*pb.BalanceSheetReport, error)

	// BuildIncomeStatement compiles Revenues and Expenses hierarchies.
	BuildIncomeStatement(balances []AccountBalance) (*pb.IncomeStatementReport, error)
}

// DefaultTreeRollupEngine implements the TreeRollupEngine interface.
type DefaultTreeRollupEngine struct{}

// NewTreeRollupEngine creates a new instance of DefaultTreeRollupEngine.
func NewTreeRollupEngine() TreeRollupEngine {
	return &DefaultTreeRollupEngine{}
}

func validateCurrencyAndScale(balances []AccountBalance) (string, int32, error) {
	if len(balances) == 0 {
		return "USD", 2, nil
	}
	currency := ""
	var scale int32 = -1
	for _, b := range balances {
		if b.DirectDebit == 0 && b.DirectCredit == 0 {
			continue
		}
		if b.Currency == "" {
			continue
		}
		if currency == "" {
			currency = b.Currency
			scale = b.Scale
		} else {
			if b.Currency != currency {
				return "", 0, fmt.Errorf("currency mismatch: found %s and %s", currency, b.Currency)
			}
			if b.Scale != scale {
				return "", 0, fmt.Errorf("scale mismatch: found %d and %d", scale, b.Scale)
			}
		}
	}
	if currency == "" {
		return "USD", 2, nil
	}
	return currency, scale, nil
}

func (e *DefaultTreeRollupEngine) BuildTrialBalance(balances []AccountBalance) (*pb.TrialBalanceReport, error) {
	currency, scale, err := validateCurrencyAndScale(balances)
	if err != nil {
		return nil, err
	}

	var items []*pb.TrialBalanceItem
	var totalDebit int64
	var totalCredit int64

	for _, b := range balances {
		if b.DirectDebit == 0 && b.DirectCredit == 0 {
			continue
		}
		items = append(items, &pb.TrialBalanceItem{
			AccountCode: b.Code,
			AccountName: b.Name,
			AccountType: b.Type,
			DebitAmount: &pb.Money{
				Amount:   b.DirectDebit,
				Currency: currency,
				Scale:    scale,
			},
			CreditAmount: &pb.Money{
				Amount:   b.DirectCredit,
				Currency: currency,
				Scale:    scale,
			},
		})
		totalDebit += b.DirectDebit
		totalCredit += b.DirectCredit
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].AccountCode < items[j].AccountCode
	})

	return &pb.TrialBalanceReport{
		Items: items,
		TotalDebit: &pb.Money{
			Amount:   totalDebit,
			Currency: currency,
			Scale:    scale,
		},
		TotalCredit: &pb.Money{
			Amount:   totalCredit,
			Currency: currency,
			Scale:    scale,
		},
	}, nil
}

func buildCategoryTree(balances []AccountBalance, targetTypes map[pb.AccountType]bool) ([]*TreeNode, map[string]*TreeNode) {
	nodes := make([]*TreeNode, 0)
	nodeMap := make(map[string]*TreeNode)

	for _, b := range balances {
		if targetTypes[b.Type] {
			node := &TreeNode{
				ID:           b.AccountID,
				Code:         b.Code,
				Name:         b.Name,
				Type:         b.Type,
				DirectDebit:  b.DirectDebit,
				DirectCredit: b.DirectCredit,
				ParentID:     b.ParentID,
				Children:     nil,
			}
			nodes = append(nodes, node)
			nodeMap[node.ID] = node
		}
	}

	var roots []*TreeNode
	for _, n := range nodes {
		if n.ParentID != "" {
			if parent, exists := nodeMap[n.ParentID]; exists {
				parent.Children = append(parent.Children, n)
				continue
			}
		}
		roots = append(roots, n)
	}

	var sortChildren func(n *TreeNode)
	sortChildren = func(n *TreeNode) {
		sort.Slice(n.Children, func(i, j int) bool {
			return n.Children[i].Code < n.Children[j].Code
		})
		for _, child := range n.Children {
			sortChildren(child)
		}
	}

	for _, r := range roots {
		sortChildren(r)
	}

	sort.Slice(roots, func(i, j int) bool {
		return roots[i].Code < roots[j].Code
	})

	return roots, nodeMap
}

func toFinancialNode(n *TreeNode, currency string, scale int32) *pb.FinancialNode {
	if n == nil {
		return nil
	}
	pbNode := &pb.FinancialNode{
		AccountCode: n.Code,
		AccountName: n.Name,
		Balance: &pb.Money{
			Amount:   n.RolledUpBalance,
			Currency: currency,
			Scale:    scale,
		},
		Children: make([]*pb.FinancialNode, 0, len(n.Children)),
	}
	for _, child := range n.Children {
		pbNode.Children = append(pbNode.Children, toFinancialNode(child, currency, scale))
	}
	return pbNode
}

func (e *DefaultTreeRollupEngine) BuildBalanceSheet(balances []AccountBalance, asOfDate time.Time) (*pb.BalanceSheetReport, error) {
	currency, scale, err := validateCurrencyAndScale(balances)
	if err != nil {
		return nil, err
	}

	// 1. Roll up Revenue and Expense to calculate Net Income
	revenueRoots, _ := buildCategoryTree(balances, map[pb.AccountType]bool{pb.AccountType_ACCOUNT_TYPE_REVENUE: true})
	revenueRoot := &TreeNode{
		ID:       "virtual_revenue_root",
		Code:     "4",
		Name:     "Revenue",
		Type:     pb.AccountType_ACCOUNT_TYPE_REVENUE,
		Children: revenueRoots,
	}
	revenueRoot.Rollup()

	expenseRoots, _ := buildCategoryTree(balances, map[pb.AccountType]bool{pb.AccountType_ACCOUNT_TYPE_EXPENSE: true})
	expenseRoot := &TreeNode{
		ID:       "virtual_expense_root",
		Code:     "5",
		Name:     "Expense",
		Type:     pb.AccountType_ACCOUNT_TYPE_EXPENSE,
		Children: expenseRoots,
	}
	expenseRoot.Rollup()

	netIncome := revenueRoot.RolledUpBalance - expenseRoot.RolledUpBalance

	// 2. Build Assets tree
	assetsRoots, _ := buildCategoryTree(balances, map[pb.AccountType]bool{pb.AccountType_ACCOUNT_TYPE_ASSET: true})
	assetsRoot := &TreeNode{
		ID:       "virtual_assets_root",
		Code:     "1",
		Name:     "Assets",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		Children: assetsRoots,
	}
	assetsRoot.Rollup()

	// 3. Build Liabilities tree
	liabilitiesRoots, _ := buildCategoryTree(balances, map[pb.AccountType]bool{pb.AccountType_ACCOUNT_TYPE_LIABILITY: true})
	liabilitiesRoot := &TreeNode{
		ID:       "virtual_liabilities_root",
		Code:     "2",
		Name:     "Liabilities",
		Type:     pb.AccountType_ACCOUNT_TYPE_LIABILITY,
		Children: liabilitiesRoots,
	}
	liabilitiesRoot.Rollup()

	// 4. Build Equity tree
	equityRoots, _ := buildCategoryTree(balances, map[pb.AccountType]bool{pb.AccountType_ACCOUNT_TYPE_EQUITY: true})
	
	if found := findNodeByCode(equityRoots, "3999"); found != nil {
		found.DirectCredit += netIncome
	} else {
		// Create Retained Earnings Node and inject it into Equity children
		retainedEarningsNode := &TreeNode{
			ID:              "virtual_retained_earnings",
			Code:            "3999",
			Name:            "Retained Earnings (YTD / Current Period)",
			Type:            pb.AccountType_ACCOUNT_TYPE_EQUITY,
			DirectDebit:     0,
			DirectCredit:    netIncome,
			RolledUpBalance: netIncome,
		}
		
		equityRoots = append(equityRoots, retainedEarningsNode)
		sort.Slice(equityRoots, func(i, j int) bool {
			return equityRoots[i].Code < equityRoots[j].Code
		})
	}

	equityRoot := &TreeNode{
		ID:       "virtual_equity_root",
		Code:     "3",
		Name:     "Equity",
		Type:     pb.AccountType_ACCOUNT_TYPE_EQUITY,
		Children: equityRoots,
	}
	equityRoot.Rollup()

	netAssets := assetsRoot.RolledUpBalance - liabilitiesRoot.RolledUpBalance

	return &pb.BalanceSheetReport{
		Assets:      toFinancialNode(assetsRoot, currency, scale),
		Liabilities: toFinancialNode(liabilitiesRoot, currency, scale),
		Equity:      toFinancialNode(equityRoot, currency, scale),
		NetAssets: &pb.Money{
			Amount:   netAssets,
			Currency: currency,
			Scale:    scale,
		},
	}, nil
}

func (e *DefaultTreeRollupEngine) BuildIncomeStatement(balances []AccountBalance) (*pb.IncomeStatementReport, error) {
	currency, scale, err := validateCurrencyAndScale(balances)
	if err != nil {
		return nil, err
	}

	revenueRoots, _ := buildCategoryTree(balances, map[pb.AccountType]bool{pb.AccountType_ACCOUNT_TYPE_REVENUE: true})
	revenueRoot := &TreeNode{
		ID:       "virtual_revenue_root",
		Code:     "4",
		Name:     "Revenue",
		Type:     pb.AccountType_ACCOUNT_TYPE_REVENUE,
		Children: revenueRoots,
	}
	revenueRoot.Rollup()

	expenseRoots, _ := buildCategoryTree(balances, map[pb.AccountType]bool{pb.AccountType_ACCOUNT_TYPE_EXPENSE: true})
	expenseRoot := &TreeNode{
		ID:       "virtual_expense_root",
		Code:     "5",
		Name:     "Expense",
		Type:     pb.AccountType_ACCOUNT_TYPE_EXPENSE,
		Children: expenseRoots,
	}
	expenseRoot.Rollup()

	netIncome := revenueRoot.RolledUpBalance - expenseRoot.RolledUpBalance

	return &pb.IncomeStatementReport{
		Revenue: toFinancialNode(revenueRoot, currency, scale),
		Expense: toFinancialNode(expenseRoot, currency, scale),
		NetIncome: &pb.Money{
			Amount:   netIncome,
			Currency: currency,
			Scale:    scale,
		},
	}, nil
}

func findNodeByCode(nodes []*TreeNode, code string) *TreeNode {
	for _, node := range nodes {
		if node.Code == code {
			return node
		}
		if found := findNodeByCode(node.Children, code); found != nil {
			return found
		}
	}
	return nil
}
