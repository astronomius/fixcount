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

func TestGrpcLedgerPoster_PostInvoiceIssuance(t *testing.T) {
	mockClient := &mockLedgerServiceClient{}
	poster := NewGrpcLedgerPoster(mockClient)

	orgCtx := &pb.OrgContext{
		OrgId:  "test-org-123",
		UserId: "test-user-456",
		Role:   "admin",
	}
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), orgCtx)

	inv := &pb.Invoice{
		Id:         "invoice-123",
		OrgId:      "test-org-123",
		CustomerId: "customer-456",
		IssueDate:  timestamppb.New(time.Now()),
		Amount: &pb.Money{
			Amount:   500,
			Currency: "USD",
			Scale:    2,
		},
		Lines: []*pb.InvoiceLine{
			{
				Amount:    &pb.Money{Amount: 300, Currency: "USD", Scale: 2},
				AccountId: "4000",
			},
			{
				Amount:    &pb.Money{Amount: 200, Currency: "USD", Scale: 2},
				AccountId: "4100",
			},
		},
	}

	_, err := poster.PostInvoiceIssuance(ctx, inv)
	if err != nil {
		t.Fatalf("failed to post invoice issuance: %v", err)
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
	if req.Entry.OrgId != inv.OrgId {
		t.Errorf("expected OrgId %s, got %s", inv.OrgId, req.Entry.OrgId)
	}

	// Verify lines: 1 debit leg for 1200 + 2 credit legs
	if len(req.Entry.Lines) != 3 {
		t.Fatalf("expected 3 entry lines, got %d", len(req.Entry.Lines))
	}

	// First line must be Debit: 1200
	debitLine := req.Entry.Lines[0]
	if debitLine.AccountId != "1200" {
		t.Errorf("expected debit account ID '1200', got '%s'", debitLine.AccountId)
	}
	if debitLine.Debit == nil || debitLine.Debit.Amount != 500 {
		t.Errorf("expected debit amount 500, got %+v", debitLine.Debit)
	}
	if debitLine.Credit != nil {
		t.Errorf("expected credit to be nil/unset on debit line, got %+v", debitLine.Credit)
	}

	// Verify credit legs
	credits := req.Entry.Lines[1:]
	for i, line := range inv.Lines {
		creditLine := credits[i]
		if creditLine.AccountId != line.AccountId {
			t.Errorf("expected credit account ID '%s', got '%s'", line.AccountId, creditLine.AccountId)
		}
		if creditLine.Credit == nil || creditLine.Credit.Amount != line.Amount.Amount {
			t.Errorf("expected credit amount %d, got %+v", line.Amount.Amount, creditLine.Credit)
		}
		if creditLine.Debit != nil {
			t.Errorf("expected debit to be nil on credit line, got %+v", creditLine.Debit)
		}
	}
}

func TestGrpcLedgerPoster_PostInvoicePayment(t *testing.T) {
	mockClient := &mockLedgerServiceClient{}
	poster := NewGrpcLedgerPoster(mockClient)

	orgCtx := &pb.OrgContext{
		OrgId:  "test-org-123",
		UserId: "test-user-456",
		Role:   "admin",
	}
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), orgCtx)

	inv := &pb.Invoice{
		Id:         "invoice-123",
		OrgId:      "test-org-123",
		CustomerId: "customer-456",
		Amount: &pb.Money{
			Amount:   500,
			Currency: "USD",
			Scale:    2,
		},
	}

	paymentAmount := &pb.Money{Amount: 500, Currency: "USD", Scale: 2}

	_, err := poster.PostInvoicePayment(ctx, inv, paymentAmount, time.Now(), "1000")
	if err != nil {
		t.Fatalf("failed to post invoice payment: %v", err)
	}

	req := mockClient.lastRequest
	if req == nil {
		t.Fatal("expected request, got nil")
	}

	if len(req.Entry.Lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(req.Entry.Lines))
	}

	// Debit 1000, Credit 1200
	debitLine := req.Entry.Lines[0]
	if debitLine.AccountId != "1000" || debitLine.Debit.Amount != 500 {
		t.Errorf("expected Debit 1000, got %+v", debitLine)
	}

	creditLine := req.Entry.Lines[1]
	if creditLine.AccountId != "1200" || creditLine.Credit.Amount != 500 {
		t.Errorf("expected Credit 1200, got %+v", creditLine)
	}
}

func TestGrpcLedgerPoster_RollbackErrorPropagation(t *testing.T) {
	mockClient := &mockLedgerServiceClient{
		errToReturn: errors.New("gRPC failed"),
	}
	poster := NewGrpcLedgerPoster(mockClient)

	orgCtx := &pb.OrgContext{OrgId: "test-org-123"}
	ctx := authinterceptor.ContextWithOrgContext(context.Background(), orgCtx)

	inv := &pb.Invoice{Amount: &pb.Money{Amount: 100}}
	_, err := poster.PostInvoiceIssuance(ctx, inv)
	if err == nil {
		t.Fatal("expected error from gRPC call propagation, got nil")
	}
}
