package domain

import (
	"context"
	"testing"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestInvoiceValidator_ValidateInvoice(t *testing.T) {
	v := NewInvoiceValidator()
	ctx := context.Background()

	validCustomerUUID := "c60a2b0e-b79e-4e4b-9e4a-b50a03d19c6a"

	tests := []struct {
		name    string
		invoice *pb.Invoice
		wantErr bool
	}{
		{
			name: "Valid Invoice",
			invoice: &pb.Invoice{
				CustomerId: validCustomerUUID,
				IssueDate:  timestamppb.New(time.Now()),
				DueDate:    timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.InvoiceLine{
					{
						Quantity: 2.0,
						UnitPrice: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
						Amount: &pb.Money{
							Amount:   200,
							Currency: "USD",
							Scale:    2,
						},
						AccountId: "4000",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid Customer ID UUID Format",
			invoice: &pb.Invoice{
				CustomerId: "not-a-uuid",
				IssueDate:  timestamppb.New(time.Now()),
				DueDate:    timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.InvoiceLine{
					{
						Quantity: 2.0,
						UnitPrice: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
						Amount: &pb.Money{
							Amount:   200,
							Currency: "USD",
							Scale:    2,
						},
						AccountId: "4000",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "No lines",
			invoice: &pb.Invoice{
				CustomerId: validCustomerUUID,
				IssueDate:  timestamppb.New(time.Now()),
				DueDate:    timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   0,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.InvoiceLine{},
			},
			wantErr: true,
		},
		{
			name: "Due date before issue date",
			invoice: &pb.Invoice{
				CustomerId: validCustomerUUID,
				IssueDate:  timestamppb.New(time.Now()),
				DueDate:    timestamppb.New(time.Now().Add(-24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.InvoiceLine{
					{
						Quantity: 2.0,
						UnitPrice: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
						Amount: &pb.Money{
							Amount:   200,
							Currency: "USD",
							Scale:    2,
						},
						AccountId: "4000",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "Quantity is zero or negative",
			invoice: &pb.Invoice{
				CustomerId: validCustomerUUID,
				IssueDate:  timestamppb.New(time.Now()),
				DueDate:    timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   0,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.InvoiceLine{
					{
						Quantity: 0.0,
						UnitPrice: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
						Amount: &pb.Money{
							Amount:   0,
							Currency: "USD",
							Scale:    2,
						},
						AccountId: "4000",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "Line quantity * price mismatch",
			invoice: &pb.Invoice{
				CustomerId: validCustomerUUID,
				IssueDate:  timestamppb.New(time.Now()),
				DueDate:    timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.InvoiceLine{
					{
						Quantity: 2.0,
						UnitPrice: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
						Amount: &pb.Money{
							Amount:   150, // Mismatch (expected 200)
							Currency: "USD",
							Scale:    2,
						},
						AccountId: "4000",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "Invoice total sum mismatch",
			invoice: &pb.Invoice{
				CustomerId: validCustomerUUID,
				IssueDate:  timestamppb.New(time.Now()),
				DueDate:    timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   300, // Mismatch (expected 200)
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.InvoiceLine{
					{
						Quantity: 2.0,
						UnitPrice: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
						Amount: &pb.Money{
							Amount:   200,
							Currency: "USD",
							Scale:    2,
						},
						AccountId: "4000",
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.ValidateInvoice(ctx, tt.invoice)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateInvoice() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestInvoiceValidator_ValidateInvoicePayment(t *testing.T) {
	v := NewInvoiceValidator()
	ctx := context.Background()

	invoice := &pb.Invoice{
		Amount: &pb.Money{
			Amount:   500,
			Currency: "USD",
			Scale:    2,
		},
	}

	tests := []struct {
		name          string
		paymentAmount *pb.Money
		unpaidBalance *pb.Money
		wantErr       bool
	}{
		{
			name: "Valid Payment",
			paymentAmount: &pb.Money{
				Amount:   200,
				Currency: "USD",
				Scale:    2,
			},
			unpaidBalance: &pb.Money{
				Amount:   500,
				Currency: "USD",
				Scale:    2,
			},
			wantErr: false,
		},
		{
			name: "Payment amount zero",
			paymentAmount: &pb.Money{
				Amount:   0,
				Currency: "USD",
				Scale:    2,
			},
			unpaidBalance: &pb.Money{
				Amount:   500,
				Currency: "USD",
				Scale:    2,
			},
			wantErr: true,
		},
		{
			name: "Payment currency mismatch",
			paymentAmount: &pb.Money{
				Amount:   100,
				Currency: "EUR",
				Scale:    2,
			},
			unpaidBalance: &pb.Money{
				Amount:   500,
				Currency: "USD",
				Scale:    2,
			},
			wantErr: true,
		},
		{
			name: "Payment exceeds unpaid balance",
			paymentAmount: &pb.Money{
				Amount:   600,
				Currency: "USD",
				Scale:    2,
			},
			unpaidBalance: &pb.Money{
				Amount:   500,
				Currency: "USD",
				Scale:    2,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.ValidateInvoicePayment(ctx, invoice, tt.paymentAmount, tt.unpaidBalance)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateInvoicePayment() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}
