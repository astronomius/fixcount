package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

type mockAccountServer struct {
	pb.UnimplementedAccountServiceServer
	lastMetadata metadata.MD
}

func (m *mockAccountServer) ListAccounts(ctx context.Context, req *pb.ListAccountsRequest) (*pb.ListAccountsResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	m.lastMetadata = md

	if req.GetContext() != nil && req.GetContext().GetOrgId() == "fail-tenant" {
		return nil, status.Error(codes.PermissionDenied, "unauthorized tenant access")
	}

	return &pb.ListAccountsResponse{
		Accounts: []*pb.Account{
			{
				Id:    "acc-1",
				OrgId: "org-1",
				Code:  "1000",
				Name:  "Cash",
				Type:  pb.AccountType_ACCOUNT_TYPE_ASSET,
			},
		},
	}, nil
}

func TestApiGatewayCORSAndForwarding(t *testing.T) {
	// 1. Start a mock gRPC server
	lis, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer lis.Close()

	mockSrv := &mockAccountServer{}
	grpcServer := grpc.NewServer()
	pb.RegisterAccountServiceServer(grpcServer, mockSrv)

	go func() {
		_ = grpcServer.Serve(lis)
	}()
	defer grpcServer.Stop()

	// 2. Set up the gateway mux pointing to the mock server
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gwMux := runtime.NewServeMux(
		runtime.WithIncomingHeaderMatcher(customHeaderMatcher),
	)

	opts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	err = pb.RegisterAccountServiceHandlerFromEndpoint(ctx, gwMux, lis.Addr().String(), opts)
	if err != nil {
		t.Fatalf("failed to register account handler: %v", err)
	}

	// Wrap in CORS middleware
	handler := withCORS(gwMux)

	// 3. Test CORS preflight OPTIONS request
	t.Run("CORS_OPTIONS_Preflight", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/accounts", nil)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
			t.Errorf("unexpected Access-Control-Allow-Origin: %s", rec.Header().Get("Access-Control-Allow-Origin"))
		}
		if rec.Header().Get("Access-Control-Allow-Methods") == "" {
			t.Error("missing Access-Control-Allow-Methods header")
		}
	})

	// 4. Test GET accounts forwarding Authorization header and mapping response
	t.Run("GET_Accounts_With_Authorization", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
		req.Header.Set("Authorization", "Bearer my-jwt-token")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		// Verify header was forwarded as gRPC metadata
		auths := mockSrv.lastMetadata.Get("authorization")
		if len(auths) == 0 || auths[0] != "Bearer my-jwt-token" {
			t.Errorf("expected authorization metadata to be 'Bearer my-jwt-token', got: %v", auths)
		}

		// Verify response payload parsing
		var resp pb.ListAccountsResponse
		if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to parse JSON response: %v", err)
		}

		if len(resp.Accounts) != 1 || resp.Accounts[0].Name != "Cash" {
			t.Errorf("unexpected response content: %v", resp.Accounts)
		}
	})

	// 5. Test status code translation (e.g. PermissionDenied -> 403)
	t.Run("Status_Code_Translation", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts?context.orgId=fail-tenant", nil)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("expected status 403 (Forbidden) for PermissionDenied gRPC status, got %d", rec.Code)
		}
	})
}
