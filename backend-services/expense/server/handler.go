package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/expense/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/expense/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ExpenseServer struct {
	pb.UnimplementedExpenseServiceServer
	repo         db.BillRepository
	validator    domain.DocumentValidator
	ledgerPoster LedgerPoster
	txManager    *authinterceptor.TransactionManager
}

func NewExpenseServer(dbConn *sql.DB, repo db.BillRepository, validator domain.DocumentValidator, poster LedgerPoster) *ExpenseServer {
	return &ExpenseServer{
		repo:         repo,
		validator:    validator,
		ledgerPoster: poster,
		txManager:    authinterceptor.NewTransactionManager(dbConn),
	}
}

func (s *ExpenseServer) CreateBill(ctx context.Context, req *pb.CreateBillRequest) (*pb.CreateBillResponse, error) {
	if req.GetContext() == nil || req.GetBill() == nil {
		return nil, status.Error(codes.InvalidArgument, "context and bill are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}
	req.GetBill().OrgId = authenticatedOrgID

	if err := s.validator.ValidateBill(ctx, req.GetBill()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "validation failed: %v", err)
	}

	var createdBill *pb.Bill
	err := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		createdBill, err = s.repo.CreateBillWithTx(ctx, tx, req.GetBill())
		return err
	})

	if err != nil {
		log.Printf("CreateBill error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to create bill: %v", err)
	}

	if createdBill.Status == pb.BillStatus_BILL_STATUS_OPEN {
		_, err = s.ledgerPoster.PostBillPosting(ctx, createdBill)
		if err != nil {
			compErr := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
				return s.repo.DeleteBillWithTx(ctx, tx, createdBill.Id)
			})
			if compErr != nil {
				log.Printf("Compensating transaction failed: %v", compErr)
			}
			return nil, status.Errorf(codes.Internal, "failed to post bill entry to ledger, reverted creation: %v", err)
		}
	}

	return &pb.CreateBillResponse{Bill: createdBill}, nil
}

func (s *ExpenseServer) GetBill(ctx context.Context, req *pb.GetBillRequest) (*pb.GetBillResponse, error) {
	if req.GetContext() == nil || req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "context and bill ID are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}

	bill, err := s.repo.GetBill(ctx, req.GetId())
	if err != nil {
		if err.Error() == fmt.Sprintf("bill not found: %s", req.GetId()) || errors.Is(err, sql.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "bill not found")
		}
		log.Printf("GetBill error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to retrieve bill: %v", err)
	}

	return &pb.GetBillResponse{Bill: bill}, nil
}

func (s *ExpenseServer) UpdateBill(ctx context.Context, req *pb.UpdateBillRequest) (*pb.UpdateBillResponse, error) {
	if req.GetContext() == nil || req.GetBill() == nil {
		return nil, status.Error(codes.InvalidArgument, "context and bill are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}
	req.GetBill().OrgId = authenticatedOrgID

	oldBill, err := s.repo.GetBill(ctx, req.GetBill().GetId())
	if err != nil {
		if err.Error() == fmt.Sprintf("bill not found: %s", req.GetBill().GetId()) || errors.Is(err, sql.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "bill not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to fetch existing bill: %v", err)
	}

	if err := s.validator.ValidateBill(ctx, req.GetBill()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "validation failed: %v", err)
	}

	var updatedBill *pb.Bill
	err = s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		updatedBill, err = s.repo.UpdateBillWithTx(ctx, tx, req.GetBill())
		return err
	})

	if err != nil {
		log.Printf("UpdateBill error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to update bill: %v", err)
	}

	// Check transition from DRAFT to OPEN
	if oldBill.Status == pb.BillStatus_BILL_STATUS_DRAFT && updatedBill.Status == pb.BillStatus_BILL_STATUS_OPEN {
		_, err = s.ledgerPoster.PostBillPosting(ctx, updatedBill)
		if err != nil {
			compErr := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
				return s.repo.UpdateBillStatusWithTx(ctx, tx, updatedBill.Id, pb.BillStatus_BILL_STATUS_DRAFT)
			})
			if compErr != nil {
				log.Printf("Compensating transaction failed: %v", compErr)
			}
			return nil, status.Errorf(codes.Internal, "failed to post bill entry to ledger, reverted status: %v", err)
		}
	}

	return &pb.UpdateBillResponse{Bill: updatedBill}, nil
}

func (s *ExpenseServer) PayBill(ctx context.Context, req *pb.PayBillRequest) (*pb.PayBillResponse, error) {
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
	var bill *pb.Bill
	var oldStatus pb.BillStatus
	var unpaidBalance *pb.Money

	err := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var err error
		bill, err = s.repo.GetBillForUpdateWithTx(ctx, tx, req.Id)
		if err != nil {
			return err
		}
		oldStatus = bill.Status

		unpaidBalance, err = s.repo.GetUnpaidBalanceWithTx(ctx, tx, req.Id)
		if err != nil {
			return err
		}

		if err = s.validator.ValidateBillPayment(ctx, bill, req.PaymentAmount, unpaidBalance); err != nil {
			return err
		}

		_, err = s.repo.RecordPaymentWithTx(ctx, tx, paymentID, req.Id, req.PaymentAmount, req.PaymentDate.AsTime(), "")
		if err != nil {
			return err
		}

		newUnpaidUnits := unpaidBalance.Amount - req.PaymentAmount.Amount
		if newUnpaidUnits == 0 {
			err = s.repo.UpdateBillStatusWithTx(ctx, tx, req.Id, pb.BillStatus_BILL_STATUS_PAID)
			if err != nil {
				return err
			}
			bill.Status = pb.BillStatus_BILL_STATUS_PAID
		}

		return nil
	})

	if err != nil {
		log.Printf("PayBill database error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to record payment: %v", err)
	}

	journalEntryID, postErr := s.ledgerPoster.PostBillPayment(ctx, bill, req.PaymentAmount, req.PaymentDate.AsTime(), req.CashAccountId)
	if postErr != nil {
		compErr := s.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
			if delErr := s.repo.DeletePaymentWithTx(ctx, tx, paymentID); delErr != nil {
				return delErr
			}
			if revErr := s.repo.UpdateBillStatusWithTx(ctx, tx, req.Id, oldStatus); revErr != nil {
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

	updatedBill, err := s.repo.GetBill(ctx, req.Id)
	if err == nil {
		bill = updatedBill
	}

	return &pb.PayBillResponse{
		Bill:           bill,
		JournalEntryId: journalEntryID,
	}, nil
}

func (s *ExpenseServer) ListBills(ctx context.Context, req *pb.ListBillsRequest) (*pb.ListBillsResponse, error) {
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

	bills, err := s.repo.ListBills(ctx, req.GetStatusFilter())
	if err != nil {
		log.Printf("ListBills error: %v", err)
		return nil, status.Errorf(codes.Internal, "failed to list bills: %v", err)
	}

	return &pb.ListBillsResponse{Bills: bills}, nil
}
