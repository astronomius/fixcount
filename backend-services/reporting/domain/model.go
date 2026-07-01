package domain

import (
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// AccountBalance represents a flat balance aggregate extracted from the DuckDB store.
type AccountBalance struct {
	AccountID    string
	Code         string
	Name         string
	Type         pb.AccountType
	ParentID     string
	DirectDebit  int64
	DirectCredit int64
	Currency     string
	Scale        int32
}

// TreeNode represents a node in the Chart of Accounts tree during rollup calculation.
type TreeNode struct {
	ID              string
	Code            string
	Name            string
	Type            pb.AccountType
	DirectDebit     int64
	DirectCredit    int64
	ParentID        string
	Children        []*TreeNode
	RolledUpBalance int64 // Sum of natural balance (direct + children)
}

// CalculateDirectBalance returns the balance of the node ignoring its child nodes.
func (n *TreeNode) CalculateDirectBalance() int64 {
	switch n.Type {
	case pb.AccountType_ACCOUNT_TYPE_ASSET, pb.AccountType_ACCOUNT_TYPE_EXPENSE:
		return n.DirectDebit - n.DirectCredit
	case pb.AccountType_ACCOUNT_TYPE_LIABILITY, pb.AccountType_ACCOUNT_TYPE_EQUITY, pb.AccountType_ACCOUNT_TYPE_REVENUE:
		return n.DirectCredit - n.DirectDebit
	default:
		return 0
	}
}

// Rollup computes natural balances recursively from leaf nodes to parents.
func (n *TreeNode) Rollup() int64 {
	sum := n.CalculateDirectBalance()
	for _, child := range n.Children {
		sum += child.Rollup()
	}
	n.RolledUpBalance = sum
	return sum
}
