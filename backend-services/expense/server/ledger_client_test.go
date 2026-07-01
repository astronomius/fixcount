package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type mockLedgerServiceClient struct {
	pb.LedgerServiceClient
	lastRequest *pb.CreateJournalEntryRequest
	errToReturn error
}

func (m *mockLedgerServiceClient) CreateJournalEntry(ctx context.Context, in *pb.CreateJournalEntryRequest, opts ...grpc.CallOption) (*pb.CreateJournalEntryResponse, error) {
	m.lastRequest = in
	return &pb.CreateJournalEntryResponse{}, m.errToReturn
}

func TestGrpcLedgerPoster_PostBillPosting(t *testing.T) {
	mockClient := &mockLedgerServiceClient{}
	poster := NewGrpcLedgerPoster(mockClient)

	orgCtx := &pb.OrgContext{
		OrgId:  "test-org-123",
		UserId: "test-user-456",
		Role:   "admin",
	}
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), orgCtx)

	bill := &pb.Bill{
		Id:       "bill-123",
		OrgId:    "test-org-123",
		VendorId: "vendor-456",
		BillDate: timestamppb.New(time.Now()),
		Amount: &pb.Money{
			Amount:   500,
			Currency: "USD",
			Scale:    2,
		},
		Lines: []*pb.BillLine{
			{
				Amount:    &pb.Money{Amount: 300, Currency: "USD", Scale: 2},
				AccountId: "5200",
			},
			{
				Amount:    &pb.Money{Amount: 200, Currency: "USD", Scale: 2},
				AccountId: "5300",
			},
		},
	}

	_, err := poster.PostBillPosting(ctx, bill)
	if err != nil {
		t.Fatalf("failed to post bill posting: %v", err)
	}

	req := mockClient.lastRequest
	if req == nil {
		t.Fatal("expected a gRPC request, but got nil")
	}

	// Verify OrgContext is injected correctly
	if req.Context.OrgId != orgCtx.OrgId || req.Context.UserId != orgCtx.UserId || req.Context.Role != orgCtx.Role {
		t.Errorf("incorrect context: got %+v, expected %+v", req.Context, orgCtx)
	}

	// Verify entry values
	if req.Entry.OrgId != bill.OrgId {
		t.Errorf("expected OrgId %s, got %s", bill.OrgId, req.Entry.OrgId)
	}

	// Verify lines: 2 debit legs + 1 credit leg (2000)
	if len(req.Entry.Lines) != 3 {
		t.Fatalf("expected 3 entry lines, got %d", len(req.Entry.Lines))
	}

	// Verify debit legs (first two)
	debits := req.Entry.Lines[0:2]
	for i, line := range bill.Lines {
		debitLine := debits[i]
		if debitLine.AccountId != line.AccountId {
			t.Errorf("expected debit account ID '%s', got '%s'", line.AccountId, debitLine.AccountId)
		}
		if debitLine.Debit == nil || debitLine.Debit.Amount != line.Amount.Amount {
			t.Errorf("expected debit amount %d, got %+v", line.Amount.Amount, debitLine.Debit)
		}
		if debitLine.Credit != nil {
			t.Errorf("expected credit to be nil on debit line, got %+v", debitLine.Credit)
		}
	}

	// Last line must be Credit: 2000
	creditLine := req.Entry.Lines[2]
	if creditLine.AccountId != "2000" {
		t.Errorf("expected credit account ID '2000', got '%s'", creditLine.AccountId)
	}
	if creditLine.Credit == nil || creditLine.Credit.Amount != 500 {
		t.Errorf("expected credit amount 500, got %+v", creditLine.Credit)
	}
	if creditLine.Debit != nil {
		t.Errorf("expected debit to be nil on credit line, got %+v", creditLine.Debit)
	}
}

func TestGrpcLedgerPoster_PostBillPayment(t *testing.T) {
	mockClient := &mockLedgerServiceClient{}
	poster := NewGrpcLedgerPoster(mockClient)

	orgCtx := &pb.OrgContext{
		OrgId:  "test-org-123",
		UserId: "test-user-456",
		Role:   "admin",
	}
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), orgCtx)

	bill := &pb.Bill{
		Id:       "bill-123",
		OrgId:    "test-org-123",
		VendorId: "vendor-456",
		Amount: &pb.Money{
			Amount:   500,
			Currency: "USD",
			Scale:    2,
		},
	}

	paymentAmount := &pb.Money{Amount: 500, Currency: "USD", Scale: 2}

	_, err := poster.PostBillPayment(ctx, bill, paymentAmount, time.Now(), "1000")
	if err != nil {
		t.Fatalf("failed to post bill payment: %v", err)
	}

	req := mockClient.lastRequest
	if req == nil {
		t.Fatal("expected request, got nil")
	}

	if len(req.Entry.Lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(req.Entry.Lines))
	}

	// Debit 2000, Credit 1000
	debitLine := req.Entry.Lines[0]
	if debitLine.AccountId != "2000" || debitLine.Debit.Amount != 500 {
		t.Errorf("expected Debit 2000, got %+v", debitLine)
	}

	creditLine := req.Entry.Lines[1]
	if creditLine.AccountId != "1000" || creditLine.Credit.Amount != 500 {
		t.Errorf("expected Credit 1000, got %+v", creditLine)
	}
}

func TestGrpcLedgerPoster_RollbackErrorPropagation(t *testing.T) {
	mockClient := &mockLedgerServiceClient{
		errToReturn: errors.New("gRPC failed"),
	}
	poster := NewGrpcLedgerPoster(mockClient)

	orgCtx := &pb.OrgContext{OrgId: "test-org-123"}
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), orgCtx)

	bill := &pb.Bill{Amount: &pb.Money{Amount: 100}}
	_, err := poster.PostBillPosting(ctx, bill)
	if err == nil {
		t.Fatal("expected error from gRPC call propagation, got nil")
	}
}
