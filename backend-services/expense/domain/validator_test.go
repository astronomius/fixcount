package domain

import (
	"context"
	"testing"
	"time"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestBillValidator_ValidateBill(t *testing.T) {
	v := NewBillValidator()
	ctx := context.Background()

	validVendorUUID := "d70b2b0e-b79e-4e4b-9e4a-b50a03d19c6b"

	tests := []struct {
		name    string
		bill    *pb.Bill
		wantErr bool
	}{
		{
			name: "Valid Bill",
			bill: &pb.Bill{
				VendorId: validVendorUUID,
				BillDate: timestamppb.New(time.Now()),
				DueDate:  timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.BillLine{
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
						AccountId: "5200",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid Vendor ID UUID Format",
			bill: &pb.Bill{
				VendorId: "not-a-uuid",
				BillDate: timestamppb.New(time.Now()),
				DueDate:  timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.BillLine{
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
						AccountId: "5200",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "No lines",
			bill: &pb.Bill{
				VendorId: validVendorUUID,
				BillDate: timestamppb.New(time.Now()),
				DueDate:  timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   0,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.BillLine{},
			},
			wantErr: true,
		},
		{
			name: "Due date before bill date",
			bill: &pb.Bill{
				VendorId: validVendorUUID,
				BillDate: timestamppb.New(time.Now()),
				DueDate:  timestamppb.New(time.Now().Add(-24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.BillLine{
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
						AccountId: "5200",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "Quantity is zero or negative",
			bill: &pb.Bill{
				VendorId: validVendorUUID,
				BillDate: timestamppb.New(time.Now()),
				DueDate:  timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   0,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.BillLine{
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
						AccountId: "5200",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "Line quantity * price mismatch",
			bill: &pb.Bill{
				VendorId: validVendorUUID,
				BillDate: timestamppb.New(time.Now()),
				DueDate:  timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   200,
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.BillLine{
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
						AccountId: "5200",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "Bill total sum mismatch",
			bill: &pb.Bill{
				VendorId: validVendorUUID,
				BillDate: timestamppb.New(time.Now()),
				DueDate:  timestamppb.New(time.Now().Add(24 * time.Hour)),
				Amount: &pb.Money{
					Amount:   300, // Mismatch (expected 200)
					Currency: "USD",
					Scale:    2,
				},
				Lines: []*pb.BillLine{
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
						AccountId: "5200",
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.ValidateBill(ctx, tt.bill)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateBill() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestBillValidator_ValidateBillPayment(t *testing.T) {
	v := NewBillValidator()
	ctx := context.Background()

	bill := &pb.Bill{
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
			err := v.ValidateBillPayment(ctx, bill, tt.paymentAmount, tt.unpaidBalance)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateBillPayment() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}
