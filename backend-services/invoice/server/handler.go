package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/invoice/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/invoice/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type InvoiceServer struct {
	pb.UnimplementedInvoiceServiceServer
	repo         db.InvoiceRepository
	validator    domain.DocumentValidator
	ledgerPoster LedgerPoster
	txManager    *authinterceptor.TransactionManager
}

func NewInvoiceServer(dbConn *sql.DB, repo db.InvoiceRepository, validator domain.DocumentValidator, poster LedgerPoster) *InvoiceServer {
	return &InvoiceServer{
		repo:         repo,
		validator:    validator,
		ledgerPoster: poster,
		txManager:    authinterceptor.NewTransactionManager(dbConn),
	}
}

func (s *InvoiceServer) CreateInvoice(ctx context.Context, req *pb.CreateInvoiceRequest) (*pb.CreateInvoiceResponse, error) {
	if req.GetContext() == nil || req.GetInvoice() == nil {
		return nil, status.Error(codes.InvalidArgument, "context and invoice are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}
	req.GetInvoice().OrgId = authenticatedOrgID

	if err := s.validator.ValidateInvoice(ctx, req.GetInvoice()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "validation failed: %v", err)
	}

	var createdInvoice *pb.Invoice
	err := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		createdInvoice, err = s.repo.CreateInvoiceWithTx(ctx, tx, req.GetInvoice())
		return err
	})

	if err != nil {
		log.Printf("CreateInvoice error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to create invoice: %v", err)
	}

	if createdInvoice.Status == pb.InvoiceStatus_INVOICE_STATUS_ISSUED {
		_, err = s.ledgerPoster.PostInvoiceIssuance(ctx, createdInvoice)
		if err != nil {
			compErr := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
				return s.repo.DeleteInvoiceWithTx(ctx, tx, createdInvoice.Id)
			})
			if compErr != nil {
				log.Printf("Compensating transaction failed: %v", compErr)
			}
			return nil, status.Errorf(codes.Internal, "failed to post invoice issuance to ledger, reverted creation: %v", err)
		}
	}

	return &pb.CreateInvoiceResponse{Invoice: createdInvoice}, nil
}

func (s *InvoiceServer) GetInvoice(ctx context.Context, req *pb.GetInvoiceRequest) (*pb.GetInvoiceResponse, error) {
	if req.GetContext() == nil || req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "context and invoice ID are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}

	inv, err := s.repo.GetInvoice(ctx, req.GetId())
	if err != nil {
		if err.Error() == fmt.Sprintf("invoice not found: %s", req.GetId()) || errors.Is(err, sql.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "invoice not found")
		}
		log.Printf("GetInvoice error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to retrieve invoice: %v", err)
	}

	return &pb.GetInvoiceResponse{Invoice: inv}, nil
}

func (s *InvoiceServer) UpdateInvoice(ctx context.Context, req *pb.UpdateInvoiceRequest) (*pb.UpdateInvoiceResponse, error) {
	if req.GetContext() == nil || req.GetInvoice() == nil {
		return nil, status.Error(codes.InvalidArgument, "context and invoice are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}
	req.GetInvoice().OrgId = authenticatedOrgID

	oldInvoice, err := s.repo.GetInvoice(ctx, req.GetInvoice().GetId())
	if err != nil {
		if err.Error() == fmt.Sprintf("invoice not found: %s", req.GetInvoice().GetId()) || errors.Is(err, sql.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "invoice not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to fetch existing invoice: %v", err)
	}

	if err := s.validator.ValidateInvoice(ctx, req.GetInvoice()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "validation failed: %v", err)
	}

	var updatedInvoice *pb.Invoice
	err = s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		updatedInvoice, err = s.repo.UpdateInvoiceWithTx(ctx, tx, req.GetInvoice())
		return err
	})

	if err != nil {
		log.Printf("UpdateInvoice error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to update invoice: %v", err)
	}

	// Check transition from DRAFT to ISSUED
	if oldInvoice.Status == pb.InvoiceStatus_INVOICE_STATUS_DRAFT && updatedInvoice.Status == pb.InvoiceStatus_INVOICE_STATUS_ISSUED {
		_, err = s.ledgerPoster.PostInvoiceIssuance(ctx, updatedInvoice)
		if err != nil {
			compErr := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
				return s.repo.UpdateInvoiceStatusWithTx(ctx, tx, updatedInvoice.Id, pb.InvoiceStatus_INVOICE_STATUS_DRAFT)
			})
			if compErr != nil {
				log.Printf("Compensating transaction failed: %v", compErr)
			}
			return nil, status.Errorf(codes.Internal, "failed to post invoice issuance to ledger, reverted status: %v", err)
		}
	}

	return &pb.UpdateInvoiceResponse{Invoice: updatedInvoice}, nil
}

func (s *InvoiceServer) PayInvoice(ctx context.Context, req *pb.PayInvoiceRequest) (*pb.PayInvoiceResponse, error) {
	if req.GetContext() == nil || req.GetId() == "" || req.GetPaymentAmount() == nil || req.GetPaymentDate() == nil {
		return nil, status.Error(codes.InvalidArgument, "missing required payment parameters")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}

	paymentID := uuid.New().String()
	var invoice *pb.Invoice
	var oldStatus pb.InvoiceStatus
	var unpaidBalance *pb.Money

	err := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		invoice, err = s.repo.GetInvoiceForUpdateWithTx(ctx, tx, req.Id)
		if err != nil {
			return err
		}
		oldStatus = invoice.Status

		unpaidBalance, err = s.repo.GetUnpaidBalanceWithTx(ctx, tx, req.Id)
		if err != nil {
			return err
		}

		if err = s.validator.ValidateInvoicePayment(ctx, invoice, req.PaymentAmount, unpaidBalance); err != nil {
			return err
		}

		_, err = s.repo.RecordPaymentWithTx(ctx, tx, paymentID, req.Id, req.PaymentAmount, req.PaymentDate.AsTime(), "")
		if err != nil {
			return err
		}

		newUnpaidUnits := unpaidBalance.Amount - req.PaymentAmount.Amount
		if newUnpaidUnits == 0 {
			err = s.repo.UpdateInvoiceStatusWithTx(ctx, tx, req.Id, pb.InvoiceStatus_INVOICE_STATUS_PAID)
			if err != nil {
				return err
			}
			invoice.Status = pb.InvoiceStatus_INVOICE_STATUS_PAID
		}

		return nil
	})

	if err != nil {
		log.Printf("PayInvoice database error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to record payment: %v", err)
	}

	journalEntryID, postErr := s.ledgerPoster.PostInvoicePayment(ctx, invoice, req.PaymentAmount, req.PaymentDate.AsTime(), req.CashAccountId)
	if postErr != nil {
		compErr := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
			if delErr := s.repo.DeletePaymentWithTx(ctx, tx, paymentID); delErr != nil {
				return delErr
			}
			if revErr := s.repo.UpdateInvoiceStatusWithTx(ctx, tx, req.Id, oldStatus); revErr != nil {
				return revErr
			}
			return nil
		})
		if compErr != nil {
			log.Printf("Compensating transaction failed: %v", compErr)
		}
		return nil, status.Errorf(codes.Internal, "ledger posting failed, transaction reverted: %v", postErr)
	}

	err = s.repo.UpdatePaymentJournalEntryID(ctx, paymentID, journalEntryID)
	if err != nil {
		log.Printf("Warning: failed to update payment with journal entry ID: %v", err)
	}

	updatedInvoice, err := s.repo.GetInvoice(ctx, req.Id)
	if err == nil {
		invoice = updatedInvoice
	}

	return &pb.PayInvoiceResponse{
		Invoice:        invoice,
		JournalEntryId: journalEntryID,
	}, nil
}

func (s *InvoiceServer) ListInvoices(ctx context.Context, req *pb.ListInvoicesRequest) (*pb.ListInvoicesResponse, error) {
	if req.GetContext() == nil {
		return nil, status.Error(codes.InvalidArgument, "context is required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}

	invoices, err := s.repo.ListInvoices(ctx, req.GetStatusFilter())
	if err != nil {
		log.Printf("ListInvoices error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to list invoices: %v", err)
	}

	return &pb.ListInvoicesResponse{Invoices: invoices}, nil
}
