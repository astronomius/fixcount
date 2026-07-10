package server

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// LedgerPoster abstracts client-side interactions to CreateJournalEntry
type LedgerPoster interface {
	PostInvoiceIssuance(ctx context.Context, invoice *pb.Invoice) (string, error)
	PostInvoicePayment(ctx context.Context, invoice *pb.Invoice, paymentAmount *pb.Money, paymentDate time.Time, cashAccountID string) (string, error)
	PostBillPosting(ctx context.Context, bill *pb.Bill) (string, error)
	PostBillPayment(ctx context.Context, bill *pb.Bill, paymentAmount *pb.Money, paymentDate time.Time, cashAccountID string) (string, error)
}

type GrpcLedgerPoster struct {
	ledgerClient pb.LedgerServiceClient
	dbConn       *sql.DB
}

func NewGrpcLedgerPoster(client pb.LedgerServiceClient, dbConn *sql.DB) LedgerPoster {
	return &GrpcLedgerPoster{
		ledgerClient: client,
		dbConn:       dbConn,
	}
}

func (p *GrpcLedgerPoster) getAccountIDByCode(ctx context.Context, orgID string, code string) (string, error) {
	if p.dbConn == nil {
		return code, nil
	}
	var id string
	err := p.dbConn.QueryRowContext(ctx, "SELECT id FROM accounts WHERE org_id = $1 AND code = $2", orgID, code).Scan(&id)
	if err != nil {
		return code, nil // Fallback to code if not found (defensive)
	}
	return id, nil
}

// Helper to extract OrgContext from Go Context and inject it into request
func extractOrgContext(ctx context.Context) (*pb.OrgContext, error) {
	orgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || orgID == "" {
		return nil, fmt.Errorf("missing tenant context in calling thread")
	}
	userID, _ := authinterceptor.UserIDFromContext(ctx)
	role, _ := authinterceptor.RoleFromContext(ctx)
	return &pb.OrgContext{
		OrgId:  orgID,
		UserId: userID,
		Role:   role,
	}, nil
}

func (p *GrpcLedgerPoster) PostInvoiceIssuance(ctx context.Context, invoice *pb.Invoice) (string, error) {
	orgCtx, err := extractOrgContext(ctx)
	if err != nil {
		return "", err
	}

	entryID := uuid.New().String()

	// Rule 1: Invoice Issuance (DRAFT -> ISSUED)
	// DEBIT: 1200 (Accounts Receivable) -> Total Invoice Amount
	// CREDIT: Each Line's account_id (e.g. 4000) -> Line Amount
	lines := make([]*pb.EntryLine, 0, len(invoice.Lines)+1)

	arID, err := p.getAccountIDByCode(ctx, invoice.OrgId, "1200")
	if err != nil {
		return "", err
	}

	// Debit Leg
	lines = append(lines, &pb.EntryLine{
		AccountId: arID,
		Debit:     invoice.Amount,
	})

	// Credit Legs
	for _, line := range invoice.Lines {
		lines = append(lines, &pb.EntryLine{
			AccountId: line.AccountId,
			Credit:    line.Amount,
		})
	}

	req := &pb.CreateJournalEntryRequest{
		Context: orgCtx,
		Entry: &pb.JournalEntry{
			Id:    entryID,
			OrgId: invoice.OrgId,
			Date:  invoice.IssueDate,
			Memo:  fmt.Sprintf("Invoice Issuance - %s for Customer %s", invoice.Id, invoice.CustomerId),
			Lines: lines,
		},
	}

	_, err = p.ledgerClient.CreateJournalEntry(authinterceptor.ForwardMetadata(ctx), req)
	if err != nil {
		return "", fmt.Errorf("ledger integration failed: %w", err)
	}

	return entryID, nil
}

func (p *GrpcLedgerPoster) PostInvoicePayment(ctx context.Context, invoice *pb.Invoice, paymentAmount *pb.Money, paymentDate time.Time, cashAccountID string) (string, error) {
	orgCtx, err := extractOrgContext(ctx)
	if err != nil {
		return "", err
	}

	entryID := uuid.New().String()
	if cashAccountID == "" {
		cashAccountID = "1000" // Default Cash & Cash Equivalents
	}

	// Rule 2: Invoice Payment (ISSUED -> PAID)
	// DEBIT: cashAccountID -> Payment Amount
	// CREDIT: 1200 (Accounts Receivable) -> Payment Amount
	arID, err := p.getAccountIDByCode(ctx, invoice.OrgId, "1200")
	if err != nil {
		return "", err
	}

	lines := []*pb.EntryLine{
		{
			AccountId: cashAccountID,
			Debit:     paymentAmount,
		},
		{
			AccountId: arID,
			Credit:    paymentAmount,
		},
	}

	req := &pb.CreateJournalEntryRequest{
		Context: orgCtx,
		Entry: &pb.JournalEntry{
			Id:    entryID,
			OrgId: invoice.OrgId,
			Date:  timestamppb.New(paymentDate),
			Memo:  fmt.Sprintf("Invoice Payment - %s for Customer %s", invoice.Id, invoice.CustomerId),
			Lines: lines,
		},
	}

	_, err = p.ledgerClient.CreateJournalEntry(authinterceptor.ForwardMetadata(ctx), req)
	if err != nil {
		return "", fmt.Errorf("ledger integration failed: %w", err)
	}

	return entryID, nil
}

func (p *GrpcLedgerPoster) PostBillPosting(ctx context.Context, bill *pb.Bill) (string, error) {
	orgCtx, err := extractOrgContext(ctx)
	if err != nil {
		return "", err
	}

	entryID := uuid.New().String()

	// Rule 3: Bill Posting (DRAFT -> OPEN)
	// DEBIT: Each Line's account_id (e.g. 5200) -> Line Amount
	// CREDIT: 2000 (Accounts Payable) -> Total Bill Amount
	lines := make([]*pb.EntryLine, 0, len(bill.Lines)+1)

	// Debit Legs
	for _, line := range bill.Lines {
		lines = append(lines, &pb.EntryLine{
			AccountId: line.AccountId,
			Debit:     line.Amount,
		})
	}

	apID, err := p.getAccountIDByCode(ctx, bill.OrgId, "2000")
	if err != nil {
		return "", err
	}

	// Credit Leg
	lines = append(lines, &pb.EntryLine{
		AccountId: apID,
		Credit:    bill.Amount,
	})

	req := &pb.CreateJournalEntryRequest{
		Context: orgCtx,
		Entry: &pb.JournalEntry{
			Id:    entryID,
			OrgId: bill.OrgId,
			Date:  bill.BillDate,
			Memo:  fmt.Sprintf("Bill Entry - %s from Vendor %s", bill.Id, bill.VendorId),
			Lines: lines,
		},
	}

	_, err = p.ledgerClient.CreateJournalEntry(authinterceptor.ForwardMetadata(ctx), req)
	if err != nil {
		return "", fmt.Errorf("ledger integration failed: %w", err)
	}

	return entryID, nil
}

func (p *GrpcLedgerPoster) PostBillPayment(ctx context.Context, bill *pb.Bill, paymentAmount *pb.Money, paymentDate time.Time, cashAccountID string) (string, error) {
	orgCtx, err := extractOrgContext(ctx)
	if err != nil {
		return "", err
	}

	entryID := uuid.New().String()
	if cashAccountID == "" {
		cashAccountID = "1000" // Default Cash & Cash Equivalents
	}

	// Rule 4: Bill Payment (OPEN -> PAID)
	// DEBIT: 2000 (Accounts Payable) -> Payment Amount
	// CREDIT: cashAccountID -> Payment Amount
	apID, err := p.getAccountIDByCode(ctx, bill.OrgId, "2000")
	if err != nil {
		return "", err
	}

	lines := []*pb.EntryLine{
		{
			AccountId: apID,
			Debit:     paymentAmount,
		},
		{
			AccountId: cashAccountID,
			Credit:    paymentAmount,
		},
	}

	req := &pb.CreateJournalEntryRequest{
		Context: orgCtx,
		Entry: &pb.JournalEntry{
			Id:    entryID,
			OrgId: bill.OrgId,
			Date:  timestamppb.New(paymentDate),
			Memo:  fmt.Sprintf("Bill Payment - %s to Vendor %s", bill.Id, bill.VendorId),
			Lines: lines,
		},
	}

	_, err = p.ledgerClient.CreateJournalEntry(authinterceptor.ForwardMetadata(ctx), req)
	if err != nil {
		return "", fmt.Errorf("ledger integration failed: %w", err)
	}

	return entryID, nil
}
