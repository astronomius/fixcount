package domain

import (
	"context"
	"testing"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func TestValidateJournalEntry(t *testing.T) {
	validator := NewLedgerValidator()
	ctx := context.Background()

	orgCtx := &pb.OrgContext{
		OrgId: "org-1",
	}

	tests := []struct {
		name    string
		orgCtx  *pb.OrgContext
		entry   *pb.JournalEntry
		wantErr error
	}{
		{
			name:   "Valid entry",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: nil,
		},
		{
			name:   "Tenant mismatch",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-2",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrOrgContextMismatch,
		},
		{
			name:   "Minimum lines violation",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrMinLinesRequired,
		},
		{
			name:   "Unbalanced entry",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   120,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrUnbalancedLedger,
		},
		{
			name:   "Negative amount",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   -100,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrNonPositiveAmount,
		},
		{
			name:   "Zero amount",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   0,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   0,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrNonPositiveAmount,
		},
		{
			name:   "Single leg violation - both set",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
						Credit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrInvalidLegStructure,
		},
		{
			name:   "Single leg violation - neither set",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrNonPositiveAmount, // or ErrInvalidLegStructure, depending on handling. If both are 0, it's non-positive
		},
		{
			name:   "Currency mismatch",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   100,
							Currency: "EUR",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrCurrencyMismatch,
		},
		{
			name:   "Scale mismatch",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    3,
						},
					},
				},
			},
			wantErr: ErrScaleMismatch,
		},
		{
			name:   "Debit overflow",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit-1",
						Debit: &pb.Money{
							Amount:   9223372036854775807, // math.MaxInt64
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-debit-2",
						Debit: &pb.Money{
							Amount:   10,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit",
						Credit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrAmountOverflow,
		},
		{
			name:   "Credit overflow",
			orgCtx: orgCtx,
			entry: &pb.JournalEntry{
				Id:    "tx-1",
				OrgId: "org-1",
				Lines: []*pb.EntryLine{
					{
						AccountId: "acc-debit",
						Debit: &pb.Money{
							Amount:   100,
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit-1",
						Credit: &pb.Money{
							Amount:   9223372036854775807, // math.MaxInt64
							Currency: "USD",
							Scale:    2,
						},
					},
					{
						AccountId: "acc-credit-2",
						Credit: &pb.Money{
							Amount:   10,
							Currency: "USD",
							Scale:    2,
						},
					},
				},
			},
			wantErr: ErrAmountOverflow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validator.ValidateJournalEntry(ctx, tt.orgCtx, tt.entry)
			if err != tt.wantErr {
				t.Errorf("ValidateJournalEntry() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
