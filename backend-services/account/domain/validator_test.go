package domain

import (
	"context"
	"database/sql"
	"testing"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

type mockAccountRepository struct {
	accounts        map[string]*pb.Account
	accountsByCode  map[string]*pb.Account
	childrenMap     map[string][]string
	cycleResult     bool
	checkCycleError error
	hasAccountsVal  bool
}

func newMockRepository() *mockAccountRepository {
	return &mockAccountRepository{
		accounts:       make(map[string]*pb.Account),
		accountsByCode: make(map[string]*pb.Account),
		childrenMap:    make(map[string][]string),
	}
}

func (m *mockAccountRepository) CreateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error) {
	key := account.OrgId + ":" + account.Id
	m.accounts[key] = account
	codeKey := account.OrgId + ":" + account.Code
	m.accountsByCode[codeKey] = account
	if account.ParentId != "" {
		m.childrenMap[account.ParentId] = append(m.childrenMap[account.ParentId], account.Id)
	}
	return account, nil
}

func (m *mockAccountRepository) GetAccount(ctx context.Context, orgID string, id string) (*pb.Account, error) {
	key := orgID + ":" + id
	acc, exists := m.accounts[key]
	if !exists {
		return nil, sql.ErrNoRows
	}
	return acc, nil
}

func (m *mockAccountRepository) GetAccountByCode(ctx context.Context, orgID string, code string) (*pb.Account, error) {
	key := orgID + ":" + code
	acc, exists := m.accountsByCode[key]
	if !exists {
		return nil, sql.ErrNoRows
	}
	return acc, nil
}

func (m *mockAccountRepository) UpdateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error) {
	key := account.OrgId + ":" + account.Id
	m.accounts[key] = account
	codeKey := account.OrgId + ":" + account.Code
	m.accountsByCode[codeKey] = account
	return account, nil
}

func (m *mockAccountRepository) DeleteAccount(ctx context.Context, orgID string, id string) error {
	key := orgID + ":" + id
	delete(m.accounts, key)
	return nil
}

func (m *mockAccountRepository) ListAccounts(ctx context.Context, orgID string, typeFilter pb.AccountType) ([]*pb.Account, error) {
	var list []*pb.Account
	for _, acc := range m.accounts {
		if acc.OrgId == orgID {
			if typeFilter == pb.AccountType_ACCOUNT_TYPE_UNSPECIFIED || acc.Type == typeFilter {
				list = append(list, acc)
			}
		}
	}
	return list, nil
}

func (m *mockAccountRepository) HasAccounts(ctx context.Context, orgID string) (bool, error) {
	return m.hasAccountsVal, nil
}

func (m *mockAccountRepository) SeedAccounts(ctx context.Context, orgID string, accounts []*pb.Account) error {
	for _, acc := range accounts {
		_, _ = m.CreateAccount(ctx, acc)
	}
	m.hasAccountsVal = true
	return nil
}

func (m *mockAccountRepository) CheckCycle(ctx context.Context, proposedParentID string, childID string) (bool, error) {
	if m.checkCycleError != nil {
		return false, m.checkCycleError
	}
	return m.cycleResult, nil
}

func (m *mockAccountRepository) HasChildren(ctx context.Context, orgID string, parentID string) (bool, error) {
	children := m.childrenMap[parentID]
	return len(children) > 0, nil
}

func TestValidateCreate(t *testing.T) {
	repo := newMockRepository()
	v := NewAccountValidator(repo)
	ctx := context.Background()

	orgCtx := &pb.OrgContext{OrgId: "tenant-1"}

	// 1. Success case
	validAccount := &pb.Account{
		Id:    "acc-1",
		OrgId: "tenant-1",
		Code:  "1000",
		Name:  "Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	if err := v.ValidateCreate(ctx, orgCtx, validAccount); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	// 2. Org context mismatch
	wrongOrgCtx := &pb.OrgContext{OrgId: "tenant-2"}
	if err := v.ValidateCreate(ctx, wrongOrgCtx, validAccount); err != ErrOrgContextMismatch {
		t.Fatalf("expected ErrOrgContextMismatch, got %v", err)
	}

	// 3. Name required
	noName := &pb.Account{
		Id:    "acc-1",
		OrgId: "tenant-1",
		Code:  "1000",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	if err := v.ValidateCreate(ctx, orgCtx, noName); err != ErrAccountNameRequired {
		t.Fatalf("expected ErrAccountNameRequired, got %v", err)
	}

	// 4. Type required
	noType := &pb.Account{
		Id:    "acc-1",
		OrgId: "tenant-1",
		Code:  "1000",
		Name:  "Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_UNSPECIFIED,
	}
	if err := v.ValidateCreate(ctx, orgCtx, noType); err != ErrAccountTypeRequired {
		t.Fatalf("expected ErrAccountTypeRequired, got %v", err)
	}

	// 5. Code must be numeric
	badCode := &pb.Account{
		Id:    "acc-1",
		OrgId: "tenant-1",
		Code:  "1000A",
		Name:  "Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	if err := v.ValidateCreate(ctx, orgCtx, badCode); err != ErrInvalidCodeFormat {
		t.Fatalf("expected ErrInvalidCodeFormat, got %v", err)
	}

	// 6. Duplicate code
	_, _ = repo.CreateAccount(ctx, validAccount)
	dupAccount := &pb.Account{
		Id:    "acc-2",
		OrgId: "tenant-1",
		Code:  "1000",
		Name:  "Petty Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	if err := v.ValidateCreate(ctx, orgCtx, dupAccount); err != ErrDuplicateCode {
		t.Fatalf("expected ErrDuplicateCode, got %v", err)
	}

	// 7. Parent tenant cohesion mismatch (parent doesn't exist)
	childAccount := &pb.Account{
		Id:       "acc-3",
		OrgId:    "tenant-1",
		Code:     "1001",
		Name:     "Sub-cash",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		ParentId: "non-existent-parent",
	}
	if err := v.ValidateCreate(ctx, orgCtx, childAccount); err != ErrParentTenantMismatch {
		t.Fatalf("expected ErrParentTenantMismatch, got %v", err)
	}

	// 8. Empty org ID validation
	emptyOrgCtx := &pb.OrgContext{OrgId: ""}
	if err := v.ValidateCreate(ctx, emptyOrgCtx, validAccount); err == nil {
		t.Fatal("expected error for empty org ID in context, got nil")
	}
	emptyAccOrg := &pb.Account{
		Id:    "acc-1",
		OrgId: "",
		Code:  "1000",
		Name:  "Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	if err := v.ValidateCreate(ctx, orgCtx, emptyAccOrg); err == nil {
		t.Fatal("expected error for empty org ID in account, got nil")
	}

	// 9. Parent-child type mismatch validation
	parentAsset := &pb.Account{
		Id:    "parent-asset-id",
		OrgId: "tenant-1",
		Code:  "2000",
		Name:  "Parent Asset",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, _ = repo.CreateAccount(ctx, parentAsset)

	mismatchChild := &pb.Account{
		Id:       "child-liability-id",
		OrgId:    "tenant-1",
		Code:     "2001",
		Name:     "Child Liability",
		Type:     pb.AccountType_ACCOUNT_TYPE_LIABILITY,
		ParentId: "parent-asset-id",
	}
	if err := v.ValidateCreate(ctx, orgCtx, mismatchChild); err == nil || err.Error() != "account validation failed: sub-account type must match parent account type" {
		t.Fatalf("expected parent-child type mismatch error, got %v", err)
	}
}

func TestValidateUpdate(t *testing.T) {
	repo := newMockRepository()
	v := NewAccountValidator(repo)
	ctx := context.Background()

	orgCtx := &pb.OrgContext{OrgId: "tenant-1"}

	existing := &pb.Account{
		Id:    "acc-1",
		OrgId: "tenant-1",
		Code:  "1000",
		Name:  "Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, _ = repo.CreateAccount(ctx, existing)

	// 1. Success case
	updated := &pb.Account{
		Id:    "acc-1",
		OrgId: "tenant-1",
		Code:  "1000",
		Name:  "Cash Updated",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	if err := v.ValidateUpdate(ctx, orgCtx, existing, updated); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	// 2. Circular dependency self-parenting
	selfParented := &pb.Account{
		Id:       "acc-1",
		OrgId:    "tenant-1",
		Code:     "1000",
		Name:     "Cash",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		ParentId: "acc-1",
	}
	if err := v.ValidateUpdate(ctx, orgCtx, existing, selfParented); err != ErrCircularDependency {
		t.Fatalf("expected ErrCircularDependency, got %v", err)
	}

	// 3. Circular dependency via repository check
	parent := &pb.Account{
		Id:    "acc-parent",
		OrgId: "tenant-1",
		Code:  "1100",
		Name:  "Parent Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, _ = repo.CreateAccount(ctx, parent)

	repo.cycleResult = true // force check cycle to report loop
	circularUpdate := &pb.Account{
		Id:       "acc-1",
		OrgId:    "tenant-1",
		Code:     "1000",
		Name:     "Cash",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		ParentId: "acc-parent",
	}
	if err := v.ValidateUpdate(ctx, orgCtx, existing, circularUpdate); err != ErrCircularDependency {
		t.Fatalf("expected ErrCircularDependency, got %v", err)
	}

	// 4. Empty org ID validation in Update
	emptyOrgCtx := &pb.OrgContext{OrgId: ""}
	if err := v.ValidateUpdate(ctx, emptyOrgCtx, existing, updated); err == nil {
		t.Fatal("expected error for empty org ID in context on update, got nil")
	}
	emptyAccOrg := &pb.Account{
		Id:    "acc-1",
		OrgId: "",
		Code:  "1000",
		Name:  "Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	if err := v.ValidateUpdate(ctx, orgCtx, existing, emptyAccOrg); err == nil {
		t.Fatal("expected error for empty org ID in account on update, got nil")
	}

	// 5. Parent-child type mismatch on update
	parentAsset := &pb.Account{
		Id:    "parent-asset-2",
		OrgId: "tenant-1",
		Code:  "2002",
		Name:  "Parent Asset",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, _ = repo.CreateAccount(ctx, parentAsset)

	mismatchUpdate := &pb.Account{
		Id:       "acc-1",
		OrgId:    "tenant-1",
		Code:     "1000",
		Name:     "Cash Updated",
		Type:     pb.AccountType_ACCOUNT_TYPE_LIABILITY,
		ParentId: "parent-asset-2",
	}
	if err := v.ValidateUpdate(ctx, orgCtx, existing, mismatchUpdate); err == nil || err.Error() != "account validation failed: sub-account type must match parent account type" {
		t.Fatalf("expected parent-child type mismatch error on update, got %v", err)
	}

	// 6. Block changing type if HasChildren is true
	childOfAcc1 := &pb.Account{
		Id:       "child-of-acc-1",
		OrgId:    "tenant-1",
		Code:     "1002",
		Name:     "Child of Cash",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		ParentId: "acc-1",
	}
	_, _ = repo.CreateAccount(ctx, childOfAcc1)

	typeChangeUpdate := &pb.Account{
		Id:    "acc-1",
		OrgId: "tenant-1",
		Code:  "1000",
		Name:  "Cash",
		Type:  pb.AccountType_ACCOUNT_TYPE_LIABILITY,
	}
	if err := v.ValidateUpdate(ctx, orgCtx, existing, typeChangeUpdate); err == nil || err.Error() != "account validation failed: cannot change account type when sub-accounts exist" {
		t.Fatalf("expected type change blocked error, got %v", err)
	}
}

func TestValidateDelete(t *testing.T) {
	repo := newMockRepository()
	v := NewAccountValidator(repo)
	ctx := context.Background()

	orgCtx := &pb.OrgContext{OrgId: "tenant-1"}

	parent := &pb.Account{
		Id:    "parent-id",
		OrgId: "tenant-1",
		Code:  "1000",
		Name:  "Parent",
		Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
	}
	_, _ = repo.CreateAccount(ctx, parent)

	// Can delete if no children
	if err := v.ValidateDelete(ctx, orgCtx, "parent-id"); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	// Cannot delete if active children
	child := &pb.Account{
		Id:       "child-id",
		OrgId:    "tenant-1",
		Code:     "1001",
		Name:     "Child",
		Type:     pb.AccountType_ACCOUNT_TYPE_ASSET,
		ParentId: "parent-id",
	}
	_, _ = repo.CreateAccount(ctx, child)

	if err := v.ValidateDelete(ctx, orgCtx, "parent-id"); err != ErrDeleteActiveChildren {
		t.Fatalf("expected ErrDeleteActiveChildren, got %v", err)
	}

	// Empty org ID on delete
	emptyOrgCtx := &pb.OrgContext{OrgId: ""}
	if err := v.ValidateDelete(ctx, emptyOrgCtx, "parent-id"); err == nil {
		t.Fatal("expected error for empty org ID in context on delete, got nil")
	}
}
