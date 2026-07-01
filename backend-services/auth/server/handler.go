package server

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/mydungeon/self-accounting-microservices/backend-services/auth/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/auth/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

type AuthServer struct {
	pb.UnimplementedAuthServiceServer
	repo          db.AuthRepository
	crypto        domain.CryptoManager
	accountClient pb.AccountServiceClient
}

func NewAuthServer(repo db.AuthRepository, crypto domain.CryptoManager, accountClient pb.AccountServiceClient) *AuthServer {
	return &AuthServer{
		repo:          repo,
		crypto:        crypto,
		accountClient: accountClient,
	}
}

func (s *AuthServer) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	if req.Email == "" || req.Password == "" || req.OrgName == "" {
		return nil, status.Error(codes.InvalidArgument, "email, password, and org_name are required")
	}

	// 1. Check if user already exists
	existing, err := s.repo.GetUserByEmail(ctx, req.Email)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "database lookup failed: %v", err)
	}
	if existing != nil {
		return nil, status.Error(codes.AlreadyExists, "email already registered")
	}

	// 2. Hash password
	pwdHash, err := s.crypto.HashPassword(req.Password)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to hash password: %v", err)
	}

	// 3. Register user, organization, and membership in single transaction
	user, org, err := s.repo.RegisterTenant(ctx, req.Email, pwdHash, req.OrgName)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to register tenant: %v", err)
	}

	// 4. Generate token
	token, err := s.crypto.GenerateJWT(user.ID, org.ID, "admin")
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to generate authentication token: %v", err)
	}

	// 5. Seed default accounts downstream in account-service
	if s.accountClient != nil {
		md := metadata.Pairs("authorization", "Bearer "+token)
		outCtx := metadata.NewOutgoingContext(ctx, md)
		_, err = s.accountClient.SeedDefaultAccounts(outCtx, &pb.SeedDefaultAccountsRequest{
			Context: &pb.OrgContext{
				OrgId:  org.ID,
				UserId: user.ID,
				Role:   "admin",
			},
		})
		if err != nil {
			_ = s.repo.DeleteTenant(ctx, user.ID, org.ID)
			return nil, status.Errorf(codes.Internal, "failed to seed default accounts: %v", err)
		}
	}

	return &pb.RegisterResponse{
		Token:  token,
		UserId: user.ID,
		OrgId:  org.ID,
	}, nil
}

func (s *AuthServer) Login(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
	if req.Email == "" || req.Password == "" {
		return nil, status.Error(codes.InvalidArgument, "email and password are required")
	}

	// 1. Locate user
	user, err := s.repo.GetUserByEmail(ctx, req.Email)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "database lookup failed: %v", err)
	}
	if user == nil {
		return nil, status.Error(codes.Unauthenticated, "invalid credentials")
	}

	// 2. Verify password
	if err := s.crypto.ComparePassword(user.PasswordHash, req.Password); err != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid credentials")
	}

	// 3. Get memberships
	memberships, err := s.repo.GetUserMemberships(ctx, user.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to load user memberships: %v", err)
	}
	if len(memberships) == 0 {
		return nil, status.Error(codes.PermissionDenied, "user has no associated organizations")
	}

	// 4. Default to first org
	orgID := memberships[0].OrgID
	role := memberships[0].Role

	token, err := s.crypto.GenerateJWT(user.ID, orgID, role)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to generate token: %v", err)
	}

	return &pb.LoginResponse{
		Token: token,
	}, nil
}

func (s *AuthServer) SwitchOrg(ctx context.Context, req *pb.SwitchOrgRequest) (*pb.SwitchOrgResponse, error) {
	if req.TargetOrgId == "" {
		return nil, status.Error(codes.InvalidArgument, "target_org_id is required")
	}

	authenticatedUserID, ok := authinterceptor.UserIDFromContext(ctx)
	if !ok || authenticatedUserID == "" {
		return nil, status.Error(codes.Unauthenticated, "user is not authenticated")
	}

	// 1. Verify user membership in target organization
	m, err := s.repo.VerifyMembership(ctx, authenticatedUserID, req.TargetOrgId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to verify membership: %v", err)
	}
	if m == nil {
		return nil, status.Error(codes.PermissionDenied, "user is not a member of the target organization")
	}

	// 2. Generate a new token scoped to the target org and role
	token, err := s.crypto.GenerateJWT(authenticatedUserID, req.TargetOrgId, m.Role)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to generate token: %v", err)
	}

	return &pb.SwitchOrgResponse{
		Token: token,
	}, nil
}

func (s *AuthServer) ValidateToken(ctx context.Context, req *pb.ValidateTokenRequest) (*pb.ValidateTokenResponse, error) {
	if req.Token == "" {
		return nil, status.Error(codes.InvalidArgument, "token is required")
	}

	claims, err := s.crypto.ValidateJWT(req.Token)
	if err != nil {
		if errors.Is(err, domain.ErrExpiredToken) {
			return &pb.ValidateTokenResponse{Valid: false}, nil
		}
		return &pb.ValidateTokenResponse{Valid: false}, nil
	}

	return &pb.ValidateTokenResponse{
		Valid: true,
		Context: &pb.OrgContext{
			OrgId:  claims.OrgID,
			UserId: claims.UserID,
			Role:   claims.Role,
		},
	}, nil
}
