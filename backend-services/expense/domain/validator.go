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
	ValidateBill(ctx context.Context, bill *pb.Bill) error
	ValidateBillPayment(ctx context.Context, bill *pb.Bill, paymentAmount *pb.Money, unpaidBalance *pb.Money) error
}

type BillValidator struct{}

func NewBillValidator() DocumentValidator {
	return &BillValidator{}
}

func (v *BillValidator) ValidateBill(ctx context.Context, bill *pb.Bill) error {
	if bill == nil {
		return errors.New("bill is nil")
	}

	// UUID Formatting bounds
	if _, err := uuid.Parse(bill.VendorId); err != nil {
		return fmt.Errorf("invalid vendor ID format: %w", err)
	}

	if len(bill.Lines) == 0 {
		return errors.New("bill must have at least one line item")
	}

	// Temporal chronological logic
	if bill.BillDate == nil || bill.DueDate == nil {
		return errors.New("bill date and due date are required")
	}
	if bill.DueDate.AsTime().Before(bill.BillDate.AsTime()) {
		return errors.New("bill due date cannot be before bill date")
	}

	if bill.Amount == nil {
		return errors.New("bill total amount is required")
	}

	var computedTotal int64
	currency := bill.Amount.Currency
	scale := bill.Amount.Scale

	for _, line := range bill.Lines {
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
			return errors.New("currency mismatch between bill headers and line items")
		}
		if line.UnitPrice.Scale != scale || line.Amount.Scale != scale {
			return errors.New("scale mismatch between bill headers and line items")
		}

		// Quantity * UnitPrice math check
		expectedLineAmount := int64(math.Round(line.Quantity * float64(line.UnitPrice.Amount)))
		if expectedLineAmount != line.Amount.Amount {
			return fmt.Errorf("line amount mathematical mismatch: expected %d, got %d", expectedLineAmount, line.Amount.Amount)
		}

		computedTotal += line.Amount.Amount
	}

	if computedTotal != bill.Amount.Amount {
		return fmt.Errorf("bill total amount mismatch: expected %d, got %d", computedTotal, bill.Amount.Amount)
	}

	return nil
}

func (v *BillValidator) ValidateBillPayment(ctx context.Context, bill *pb.Bill, paymentAmount *pb.Money, unpaidBalance *pb.Money) error {
	if paymentAmount == nil || paymentAmount.Amount <= 0 {
		return errors.New("payment amount must be greater than zero")
	}
	if paymentAmount.Currency != bill.Amount.Currency {
		return fmt.Errorf("payment currency %s does not match bill currency %s", paymentAmount.Currency, bill.Amount.Currency)
	}
	if paymentAmount.Amount > unpaidBalance.Amount {
		return fmt.Errorf("payment amount %d exceeds unpaid balance %d", paymentAmount.Amount, unpaidBalance.Amount)
	}
	return nil
}
