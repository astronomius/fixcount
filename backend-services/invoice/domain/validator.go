package domain

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// DocumentValidator validates business model logic rules
type DocumentValidator interface {
	ValidateInvoice(ctx context.Context, invoice *pb.Invoice) error
	ValidateInvoicePayment(ctx context.Context, invoice *pb.Invoice, paymentAmount *pb.Money, unpaidBalance *pb.Money) error
}

type InvoiceValidator struct{}

func NewInvoiceValidator() DocumentValidator {
	return &InvoiceValidator{}
}

func (v *InvoiceValidator) ValidateInvoice(ctx context.Context, inv *pb.Invoice) error {
	if inv == nil {
		return errors.New("invoice is nil")
	}

	// UUID Formatting bounds
	if _, err := uuid.Parse(inv.CustomerId); err != nil {
		return fmt.Errorf("invalid customer ID format: %w", err)
	}

	if len(inv.Lines) == 0 {
		return errors.New("invoice must have at least one line item")
	}

	// Temporal chronological logic
	if inv.IssueDate == nil || inv.DueDate == nil {
		return errors.New("invoice issue date and due date are required")
	}
	if inv.DueDate.AsTime().Before(inv.IssueDate.AsTime()) {
		return errors.New("invoice due date cannot be before issue date")
	}

	if inv.Amount == nil {
		return errors.New("invoice total amount is required")
	}

	var computedTotal int64
	currency := inv.Amount.Currency
	scale := inv.Amount.Scale

	for _, line := range inv.Lines {
		if line.Quantity <= 0 {
			return fmt.Errorf("line item quantity must be greater than zero, got: %f", line.Quantity)
		}
		if line.UnitPrice == nil || line.UnitPrice.Amount < 0 {
			return errors.New("line item unit price must be non-negative")
		}
		if line.Amount == nil {
			return errors.New("line item amount is required")
		}
		if line.UnitPrice.Currency != currency || line.Amount.Currency != currency {
			return errors.New("currency mismatch between invoice headers and line items")
		}
		if line.UnitPrice.Scale != scale || line.Amount.Scale != scale {
			return errors.New("scale mismatch between invoice headers and line items")
		}

		// Quantity * UnitPrice math check
		expectedLineAmount := int64(math.Round(line.Quantity * float64(line.UnitPrice.Amount)))
		if expectedLineAmount != line.Amount.Amount {
			return fmt.Errorf("line amount mathematical mismatch: expected %d, got %d", expectedLineAmount, line.Amount.Amount)
		}

		computedTotal += line.Amount.Amount
	}

	if computedTotal != inv.Amount.Amount {
		return fmt.Errorf("invoice total amount mismatch: expected %d, got %d", computedTotal, inv.Amount.Amount)
	}

	return nil
}

func (v *InvoiceValidator) ValidateInvoicePayment(ctx context.Context, inv *pb.Invoice, paymentAmount *pb.Money, unpaidBalance *pb.Money) error {
	if paymentAmount == nil || paymentAmount.Amount <= 0 {
		return errors.New("payment amount must be greater than zero")
	}
	if paymentAmount.Currency != inv.Amount.Currency {
		return fmt.Errorf("payment currency %s does not match invoice currency %s", paymentAmount.Currency, inv.Amount.Currency)
	}
	if paymentAmount.Amount > unpaidBalance.Amount {
		return fmt.Errorf("payment amount %d exceeds unpaid balance %d", paymentAmount.Amount, unpaidBalance.Amount)
	}
	return nil
}
