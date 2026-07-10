package domain

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/account/db"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// AccountSeeder manages tenant initialization with standard compliant IFRS structures.
type AccountSeeder interface {
	// SeedDefaultAccounts executes idempotent seeding of the standard 13 IFRS accounts.
	SeedDefaultAccounts(ctx context.Context, orgCtx *pb.OrgContext) ([]*pb.Account, error)
}

// DefaultAccountSeeder implements the AccountSeeder contract.
type DefaultAccountSeeder struct {
	repo db.AccountRepository
}

// NewAccountSeeder returns a new instance of the DefaultAccountSeeder.
func NewAccountSeeder(repo db.AccountRepository) AccountSeeder {
	return &DefaultAccountSeeder{repo: repo}
}

// StandardIFRSTemplate returns the static definitions of the 13 compliant accounts.
var StandardIFRSTemplate = []struct {
	Code string
	Name string
	Type pb.AccountType
}{
	// Assets (1000-1999)
	{"1000", "Cash & Cash Equivalents", pb.AccountType_ACCOUNT_TYPE_ASSET},
	{"1200", "Accounts Receivable", pb.AccountType_ACCOUNT_TYPE_ASSET},
	{"1500", "Inventory", pb.AccountType_ACCOUNT_TYPE_ASSET},

	// Liabilities (2000-2999)
	{"2000", "Accounts Payable", pb.AccountType_ACCOUNT_TYPE_LIABILITY},
	{"2200", "Accrued Expenses", pb.AccountType_ACCOUNT_TYPE_LIABILITY},

	// Equity (3000-3999)
	{"3000", "Share Capital", pb.AccountType_ACCOUNT_TYPE_EQUITY},
	{"3500", "Retained Earnings", pb.AccountType_ACCOUNT_TYPE_EQUITY},

	// Revenue (4000-4999)
	{"4000", "Sales Revenue", pb.AccountType_ACCOUNT_TYPE_REVENUE},
	{"4200", "Other Income", pb.AccountType_ACCOUNT_TYPE_REVENUE},

	// Expenses (5000-5999)
	{"5000", "Cost of Goods Sold (COGS)", pb.AccountType_ACCOUNT_TYPE_EXPENSE},
	{"5100", "Salary & Wages", pb.AccountType_ACCOUNT_TYPE_EXPENSE},
	{"5200", "Rent Expense", pb.AccountType_ACCOUNT_TYPE_EXPENSE},
	{"5300", "Utilities Expense", pb.AccountType_ACCOUNT_TYPE_EXPENSE},
}

// SeedDefaultAccounts executes idempotent seeding of the standard 13 IFRS accounts.
func (s *DefaultAccountSeeder) SeedDefaultAccounts(ctx context.Context, orgCtx *pb.OrgContext) ([]*pb.Account, error) {
	if orgCtx == nil || orgCtx.OrgId == "" {
		return nil, errors.New("seeding failed: organization context with non-empty OrgId is required")
	}

	// Check if organization already has accounts
	hasAcc, err := s.repo.HasAccounts(ctx, orgCtx.OrgId)
	if err != nil {
		return nil, err
	}

	if hasAcc {
		// Idempotency: return already existing accounts
		return s.repo.ListAccounts(ctx, orgCtx.OrgId, pb.AccountType_ACCOUNT_TYPE_UNSPECIFIED)
	}

	// Prepare list of accounts to seed
	var accounts []*pb.Account
	for _, tmpl := range StandardIFRSTemplate {
		accounts = append(accounts, &pb.Account{
			Id:       uuid.NewString(),
			OrgId:    orgCtx.OrgId,
			Code:     tmpl.Code,
			Name:     tmpl.Name,
			Type:     tmpl.Type,
			ParentId: "",
		})
	}

	// Seed in atomic transaction
	if err := s.repo.SeedAccounts(ctx, orgCtx.OrgId, accounts); err != nil {
		return nil, err
	}

	return accounts, nil
}
