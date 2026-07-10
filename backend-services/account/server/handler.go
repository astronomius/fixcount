package server

import (
	"context"
	"database/sql"
	"log"
	"strings"

	"github.com/mydungeon/self-accounting-microservices/backend-services/account/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/account/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AccountServer struct {
	pb.UnimplementedAccountServiceServer
	repo      db.AccountRepository
	validator domain.AccountValidator
	seeder    domain.AccountSeeder
}

func NewAccountServer(repo db.AccountRepository, validator domain.AccountValidator, seeder domain.AccountSeeder) *AccountServer {
	return &AccountServer{
		repo:      repo,
		validator: validator,
		seeder:    seeder,
	}
}

func isValidationError(err error) bool {
	if err == nil {
		return false
	}
	switch err {
	case domain.ErrInvalidCodeFormat,
		domain.ErrDuplicateCode,
		domain.ErrCircularDependency,
		domain.ErrParentTenantMismatch,
		domain.ErrDeleteActiveChildren,
		domain.ErrOrgContextMismatch,
		domain.ErrAccountNameRequired,
		domain.ErrAccountTypeRequired:
		return true
	}
	msg := err.Error()
	return strings.HasPrefix(msg, "validation failed:") || strings.HasPrefix(msg, "account validation failed:")
}

func (s *AccountServer) CreateAccount(ctx context.Context, req *pb.CreateAccountRequest) (*pb.CreateAccountResponse, error) {
	if req.GetContext() == nil || req.GetAccount() == nil {
		return nil, status.Error(codes.InvalidArgument, "context and account are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}

	err := s.validator.ValidateCreate(ctx, req.GetContext(), req.GetAccount())
	if err != nil {
		if err == domain.ErrOrgContextMismatch {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
		if err == domain.ErrDuplicateCode {
			return nil, status.Error(codes.AlreadyExists, err.Error())
		}
		if isValidationError(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		log.Printf("CreateAccount validation database error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	created, err := s.repo.CreateAccount(ctx, req.GetAccount())
	if err != nil {
		log.Printf("CreateAccount repository error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	return &pb.CreateAccountResponse{Account: created}, nil
}

func (s *AccountServer) GetAccount(ctx context.Context, req *pb.GetAccountRequest) (*pb.GetAccountResponse, error) {
	if req.GetContext() == nil || req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "context and account ID are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}

	acc, err := s.repo.GetAccount(ctx, req.GetContext().GetOrgId(), req.GetId())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "account not found")
		}
		log.Printf("GetAccount repository error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	return &pb.GetAccountResponse{Account: acc}, nil
}

func (s *AccountServer) UpdateAccount(ctx context.Context, req *pb.UpdateAccountRequest) (*pb.UpdateAccountResponse, error) {
	if req.GetContext() == nil || req.GetAccount() == nil {
		return nil, status.Error(codes.InvalidArgument, "context and account are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}

	existing, err := s.repo.GetAccount(ctx, req.GetContext().GetOrgId(), req.GetAccount().GetId())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "account not found")
		}
		log.Printf("UpdateAccount GetAccount repository error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	err = s.validator.ValidateUpdate(ctx, req.GetContext(), existing, req.GetAccount())
	if err != nil {
		if err == domain.ErrOrgContextMismatch {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
		if err == domain.ErrCircularDependency {
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		if isValidationError(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		log.Printf("UpdateAccount validation database error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	updated, err := s.repo.UpdateAccount(ctx, req.GetAccount())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "account not found")
		}
		if err == db.ErrCircularDependency {
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		if err == db.ErrParentTenantMismatch || err == db.ErrParentTypeMismatch {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		log.Printf("UpdateAccount repository error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	return &pb.UpdateAccountResponse{Account: updated}, nil
}

func (s *AccountServer) DeleteAccount(ctx context.Context, req *pb.DeleteAccountRequest) (*pb.DeleteAccountResponse, error) {
	if req.GetContext() == nil || req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "context and account ID are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "org ID mismatch")
	}

	err := s.validator.ValidateDelete(ctx, req.GetContext(), req.GetId())
	if err != nil {
		if err == domain.ErrDeleteActiveChildren {
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		if isValidationError(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		log.Printf("DeleteAccount validation database error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	err = s.repo.DeleteAccount(ctx, req.GetContext().GetOrgId(), req.GetId())
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "account not found")
		}
		log.Printf("DeleteAccount repository error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	return &pb.DeleteAccountResponse{Success: true}, nil
}

func (s *AccountServer) ListAccounts(ctx context.Context, req *pb.ListAccountsRequest) (*pb.ListAccountsResponse, error) {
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

	accs, err := s.repo.ListAccounts(ctx, req.GetContext().GetOrgId(), req.GetTypeFilter())
	if err != nil {
		log.Printf("ListAccounts repository error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	return &pb.ListAccountsResponse{Accounts: accs}, nil
}

func (s *AccountServer) SeedDefaultAccounts(ctx context.Context, req *pb.SeedDefaultAccountsRequest) (*pb.SeedDefaultAccountsResponse, error) {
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

	seeded, err := s.seeder.SeedDefaultAccounts(ctx, req.GetContext())
	if err != nil {
		log.Printf("SeedDefaultAccounts error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	return &pb.SeedDefaultAccountsResponse{SeededAccounts: seeded}, nil
}
