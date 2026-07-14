package domain

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mydungeon/self-accounting-microservices/backend-services/account/db"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

var (
	ErrInvalidCodeFormat    = errors.New("account validation failed: code must contain only numeric characters")
	ErrDuplicateCode        = errors.New("account validation failed: account code already exists in this organization")
	ErrCircularDependency   = errors.New("account validation failed: circular parent-child relationship detected")
	ErrParentTenantMismatch = errors.New("account validation failed: parent account belongs to a different organization")
	ErrDeleteActiveChildren = errors.New("account validation failed: cannot delete account with active sub-accounts")
	ErrOrgContextMismatch   = errors.New("tenant protection violated: organization context ID does not match entity org ID")
	ErrAccountNameRequired  = errors.New("account validation failed: account name cannot be empty")
	ErrAccountTypeRequired  = errors.New("account validation failed: account type must be specified")
)

// AccountValidator defines domain-level rules to safeguard chart of accounts integrity.
type AccountValidator interface {
	// ValidateCreate validates a new account payload before repository insertion.
	ValidateCreate(ctx context.Context, orgCtx *pb.OrgContext, account *pb.Account) error

	// ValidateUpdate validates modifications to an existing account payload, checking for cycles and mismatches.
	ValidateUpdate(ctx context.Context, orgCtx *pb.OrgContext, existing *pb.Account, updated *pb.Account) error

	// ValidateDelete verifies whether an account can be safely removed.
	ValidateDelete(ctx context.Context, orgCtx *pb.OrgContext, accountID string) error
}

// DefaultAccountValidator implements the AccountValidator contract.
type DefaultAccountValidator struct {
	repo db.AccountRepository
}

// NewAccountValidator returns a new instance of the DefaultAccountValidator.
func NewAccountValidator(repo db.AccountRepository) AccountValidator {
	return &DefaultAccountValidator{repo: repo}
}

// ValidateCreate validates a new account payload before repository insertion.
func (v *DefaultAccountValidator) ValidateCreate(ctx context.Context, orgCtx *pb.OrgContext, account *pb.Account) error {
	if orgCtx == nil || account == nil {
		return errors.New("validation failed: organization context and account payload are required")
	}

	if orgCtx.OrgId == "" {
		return errors.New("validation failed: organization ID is required")
	}
	if account.OrgId == "" {
		account.OrgId = orgCtx.OrgId
		// return errors.New("validation failed: account organization ID is required")
	}

	if orgCtx.OrgId != account.OrgId {
		return ErrOrgContextMismatch
	}

	if account.Name == "" {
		return ErrAccountNameRequired
	}

	if account.Type == pb.AccountType_ACCOUNT_TYPE_UNSPECIFIED {
		return ErrAccountTypeRequired
	}

	if !isNumeric(account.Code) {
		return ErrInvalidCodeFormat
	}

	// Check duplicate code
	existing, err := v.repo.GetAccountByCode(ctx, account.OrgId, account.Code)
	if err == nil && existing != nil {
		return ErrDuplicateCode
	} else if err != nil && err != sql.ErrNoRows {
		return err
	}

	// Check parent tenant cohesion
	if account.ParentId != "" {
		if account.ParentId == account.Id {
			return ErrCircularDependency
		}
		parent, err := v.repo.GetAccount(ctx, account.OrgId, account.ParentId)
		if err != nil {
			if err == sql.ErrNoRows {
				return ErrParentTenantMismatch
			}
			return err
		}
		if parent.OrgId != account.OrgId {
			return ErrParentTenantMismatch
		}
		if parent.Type != account.Type {
			return errors.New("account validation failed: sub-account type must match parent account type")
		}
	}

	return nil
}

// ValidateUpdate validates modifications to an existing account payload, checking for cycles and mismatches.
func (v *DefaultAccountValidator) ValidateUpdate(ctx context.Context, orgCtx *pb.OrgContext, existing *pb.Account, updated *pb.Account) error {
	if orgCtx == nil || existing == nil || updated == nil {
		return errors.New("validation failed: organization context, existing account, and updated account are required")
	}

	if orgCtx.OrgId == "" {
		return errors.New("validation failed: organization ID is required")
	}
	if updated.OrgId == "" {
		return errors.New("validation failed: account organization ID is required")
	}

	if orgCtx.OrgId != updated.OrgId {
		return ErrOrgContextMismatch
	}

	if existing.OrgId != updated.OrgId {
		return ErrOrgContextMismatch
	}

	if existing.Id != updated.Id {
		return errors.New("validation failed: cannot modify account ID during update")
	}

	if updated.Name == "" {
		return ErrAccountNameRequired
	}

	if updated.Type == pb.AccountType_ACCOUNT_TYPE_UNSPECIFIED {
		return ErrAccountTypeRequired
	}

	if !isNumeric(updated.Code) {
		return ErrInvalidCodeFormat
	}

	// Check if account type changes on update; block it if HasChildren() returns true
	if updated.Type != existing.Type {
		hasChildren, err := v.repo.HasChildren(ctx, updated.OrgId, updated.Id)
		if err != nil {
			return err
		}
		if hasChildren {
			return errors.New("account validation failed: cannot change account type when sub-accounts exist")
		}
	}

	// Check duplicate code if code changed
	if updated.Code != existing.Code {
		dup, err := v.repo.GetAccountByCode(ctx, updated.OrgId, updated.Code)
		if err == nil && dup != nil {
			return ErrDuplicateCode
		} else if err != nil && err != sql.ErrNoRows {
			return err
		}
	}

	// Check parent tenant cohesion & cycles
	if updated.ParentId != "" {
		if updated.ParentId == updated.Id {
			return ErrCircularDependency
		}

		parent, err := v.repo.GetAccount(ctx, updated.OrgId, updated.ParentId)
		if err != nil {
			if err == sql.ErrNoRows {
				return ErrParentTenantMismatch
			}
			return err
		}
		if parent.OrgId != updated.OrgId {
			return ErrParentTenantMismatch
		}
		if parent.Type != updated.Type {
			return errors.New("account validation failed: sub-account type must match parent account type")
		}

		// Perform cycle check
		isCircular, err := v.repo.CheckCycle(ctx, updated.ParentId, updated.Id)
		if err != nil {
			return err
		}
		if isCircular {
			return ErrCircularDependency
		}
	}

	return nil
}

// ValidateDelete verifies whether an account can be safely removed.
func (v *DefaultAccountValidator) ValidateDelete(ctx context.Context, orgCtx *pb.OrgContext, accountID string) error {
	if orgCtx == nil || accountID == "" {
		return errors.New("validation failed: organization context and account ID are required")
	}

	if orgCtx.OrgId == "" {
		return errors.New("validation failed: organization ID is required")
	}

	// Verify account exists and belongs to the tenant
	_, err := v.repo.GetAccount(ctx, orgCtx.OrgId, accountID)
	if err != nil {
		if err == sql.ErrNoRows {
			return errors.New("account validation failed: account does not exist or unauthorized")
		}
		return err
	}

	// Verify child active status
	hasChildren, err := v.repo.HasChildren(ctx, orgCtx.OrgId, accountID)
	if err != nil {
		return err
	}
	if hasChildren {
		return ErrDeleteActiveChildren
	}

	return nil
}

func isNumeric(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
