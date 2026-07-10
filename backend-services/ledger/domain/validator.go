package domain

import (
	"context"
	"errors"
	"math"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

var (
	ErrMinLinesRequired      = errors.New("ledger constraint violated: a journal entry must contain at least 2 entry lines")
	ErrUnbalancedLedger      = errors.New("ledger constraint violated: sum of debits does not equal sum of credits")
	ErrNonPositiveAmount     = errors.New("ledger constraint violated: monetary amounts must be strictly positive (> 0)")
	ErrOrgContextMismatch    = errors.New("tenant protection violated: organization context ID does not match entity org ID")
	ErrInvalidLegStructure   = errors.New("ledger constraint violated: an entry line must have exactly one debit or credit leg set")
	ErrCurrencyMismatch      = errors.New("currency violation: all entry lines must share the identical currency ISO code")
	ErrScaleMismatch         = errors.New("precision violation: all entry lines must share the identical scaling factor")
	ErrAmountOverflow        = errors.New("ledger constraint violated: monetary amount overflowed maximum bounds")
)

// LedgerValidator defines core validations to safeguard the integrity of double-entry logs.
type LedgerValidator interface {
	// ValidateJournalEntry runs structural, tenant, and mathematical checks on the incoming payload.
	ValidateJournalEntry(ctx context.Context, orgCtx *pb.OrgContext, entry *pb.JournalEntry) error
}

// DefaultLedgerValidator implements the LedgerValidator contract.
type DefaultLedgerValidator struct{}

// NewLedgerValidator generates a pointer to an active DefaultLedgerValidator.
func NewLedgerValidator() LedgerValidator {
	return &DefaultLedgerValidator{}
}

// ValidateJournalEntry runs structural, tenant, and mathematical checks on the incoming payload.
func (v *DefaultLedgerValidator) ValidateJournalEntry(ctx context.Context, orgCtx *pb.OrgContext, entry *pb.JournalEntry) error {
	if orgCtx == nil || entry == nil {
		return errors.New("invalid arguments: context or entry is nil")
	}

	// 1. Tenant cohesion check
	if entry.OrgId != orgCtx.OrgId {
		return ErrOrgContextMismatch
	}

	// 2. Minimum 2 lines
	if len(entry.Lines) < 2 {
		return ErrMinLinesRequired
	}

	var expectedCurrency string
	var expectedScale int32
	var totalDebit int64
	var totalCredit int64

	for i, line := range entry.Lines {
		var debitAmount int64
		var creditAmount int64

		if line.Debit != nil {
			debitAmount = line.Debit.Amount
		}
		if line.Credit != nil {
			creditAmount = line.Credit.Amount
		}

		// Check for strictly positive amounts
		if debitAmount < 0 || creditAmount < 0 {
			return ErrNonPositiveAmount
		}

		// Single leg structure check
		if debitAmount == 0 && creditAmount == 0 {
			return ErrNonPositiveAmount
		}
		if debitAmount > 0 && creditAmount > 0 {
			return ErrInvalidLegStructure
		}

		// Extract currency and scale
		var currency string
		var scale int32
		if debitAmount > 0 {
			if line.Debit == nil {
				return ErrInvalidLegStructure
			}
			currency = line.Debit.Currency
			scale = line.Debit.Scale
			if debitAmount > math.MaxInt64-totalDebit {
				return ErrAmountOverflow
			}
			totalDebit += debitAmount
		} else {
			if line.Credit == nil {
				return ErrInvalidLegStructure
			}
			currency = line.Credit.Currency
			scale = line.Credit.Scale
			if creditAmount > math.MaxInt64-totalCredit {
				return ErrAmountOverflow
			}
			totalCredit += creditAmount
		}

		if currency == "" {
			return ErrCurrencyMismatch
		}

		// Validate currency/scale match across lines
		if i == 0 {
			expectedCurrency = currency
			expectedScale = scale
		} else {
			if currency != expectedCurrency {
				return ErrCurrencyMismatch
			}
			if scale != expectedScale {
				return ErrScaleMismatch
			}
		}
	}

	// 4. Balanced debits/credits check
	if totalDebit != totalCredit {
		return ErrUnbalancedLedger
	}

	return nil
}
