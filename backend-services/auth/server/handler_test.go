package server

import (
	"context"
	"database/sql"
	"net"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	accountdb "github.com/mydungeon/self-accounting-microservices/backend-services/account/db"
	accountdomain "github.com/mydungeon/self-accounting-microservices/backend-services/account/domain"
	accountserver "github.com/mydungeon/self-accounting-microservices/backend-services/account/server"
	"github.com/mydungeon/self-accounting-microservices/backend-services/auth/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/auth/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func runMigrations(t *testing.T, dbConn *sql.DB) {
	t.Helper()

	tearDownSQLs := []string{
		"DROP POLICY IF EXISTS tenant_entry_lines_policy ON entry_lines;",
		"DROP POLICY IF EXISTS tenant_journal_entries_policy ON journal_entries;",
		"DROP POLICY IF EXISTS tenant_accounts_policy ON accounts;",
		"DROP TABLE IF EXISTS entry_lines;",
		"DROP TABLE IF EXISTS journal_entries;",
		"DROP TABLE IF EXISTS accounts;",
		"DROP TABLE IF EXISTS memberships;",
		"DROP TABLE IF EXISTS organizations;",
		"DROP TABLE IF EXISTS users;",
	}
	for _, sqlCmd := range tearDownSQLs {
		_, _ = dbConn.Exec(sqlCmd)
	}

	migrations := []string{
		"../db/migrations/000001_create_auth_schema.up.sql",
		"../../account/db/migrations/000001_create_accounts.up.sql",
		"../../account/db/migrations/000002_enable_rls.up.sql",
		"../../ledger/db/migrations/000001_create_journal_entries.up.sql",
		"../../ledger/db/migrations/000002_create_entry_lines.up.sql",
		"../../ledger/db/migrations/000003_add_pagination_index.up.sql",
		"../../ledger/db/migrations/000004_enable_rls.up.sql",
	}

	for _, path := range migrations {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read migration file %s: %v", path, err)
		}
		_, err = dbConn.Exec(string(content))
		if err != nil {
			t.Fatalf("failed to run migration %s: %v", path, err)
		}
	}
}

func TestE2ERegistrationAndSeedingFlow(t *testing.T) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "host=localhost port=5432 user=ledger_svc_user password=ledger_secure_password dbname=accounting_ledger sslmode=disable"
	}

	dbConn, err := sql.Open("postgres", connStr)
	if err != nil {
		t.Fatalf("failed to connect to database: %v", err)
	}
	defer dbConn.Close()

	if err := dbConn.Ping(); err != nil {
		t.Skip("skipping E2E integration test since database is offline")
	}

	runMigrations(t, dbConn)

	crypto := domain.NewBcryptHMACCryptoManager("test-jwt-secret-key-123456", 15*time.Minute, 4)
	authRepo := db.NewPostgresAuthRepository(dbConn)

	// 1. Setup in-memory gRPC servers
	authLis := bufconn.Listen(1024 * 1024)
	accountLis := bufconn.Listen(1024 * 1024)

	// We need authClient to configure the interceptor on the AccountService
	authDialer := func(context.Context, string) (net.Conn, error) {
		return authLis.Dial()
	}
	authConn, err := grpc.DialContext(context.Background(), "bufnet-auth", 
		grpc.WithContextDialer(authDialer), 
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to dial auth bufnet: %v", err)
	}
	defer authConn.Close()
	authClient := pb.NewAuthServiceClient(authConn)

	// Setup account service server with the interceptor configured to authenticate using our authClient
	interceptor := authinterceptor.NewAuthInterceptor(authClient, []string{})
	accountServerInstance := grpc.NewServer(
		grpc.UnaryInterceptor(interceptor.UnaryServerInterceptor()),
		grpc.StreamInterceptor(interceptor.StreamServerInterceptor()),
	)

	accountRepo := accountdb.NewPostgresAccountRepository(dbConn)
	accountValidator := accountdomain.NewAccountValidator(accountRepo)
	accountSeeder := accountdomain.NewAccountSeeder(accountRepo)
	accountServerImpl := accountserver.NewAccountServer(accountRepo, accountValidator, accountSeeder)
	pb.RegisterAccountServiceServer(accountServerInstance, accountServerImpl)

	go func() {
		if err := accountServerInstance.Serve(accountLis); err != nil {
			panic(err)
		}
	}()
	defer accountServerInstance.GracefulStop()

	// Connect auth service to our in-memory account-service client
	accountDialer := func(context.Context, string) (net.Conn, error) {
		return accountLis.Dial()
	}
	accountConn, err := grpc.DialContext(context.Background(), "bufnet-account",
		grpc.WithContextDialer(accountDialer),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to dial account bufnet: %v", err)
	}
	defer accountConn.Close()
	accountClient := pb.NewAccountServiceClient(accountConn)

	// Start auth service server
	authServerInstance := grpc.NewServer()
	authServerImpl := NewAuthServer(authRepo, crypto, accountClient)
	pb.RegisterAuthServiceServer(authServerInstance, authServerImpl)

	go func() {
		if err := authServerInstance.Serve(authLis); err != nil {
			panic(err)
		}
	}()
	defer authServerInstance.GracefulStop()

	// 2. Perform E2E Registration Flow
	ctx := context.Background()
	email := "test-owner@acme.com"
	password := "securepassword123"
	orgName := "Acme Corp"

	regResp, err := authClient.Register(ctx, &pb.RegisterRequest{
		Email:   email,
		Password: password,
		OrgName:  orgName,
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	if regResp.Token == "" {
		t.Error("expected non-empty auth token")
	}
	if regResp.UserId == "" {
		t.Error("expected non-empty user ID")
	}
	if regResp.OrgId == "" {
		t.Error("expected non-empty org ID")
	}

	// 3. Verify database entries for user, organization, and membership
	var userCount int
	err = dbConn.QueryRow("SELECT COUNT(*) FROM users WHERE email = $1", email).Scan(&userCount)
	if err != nil || userCount != 1 {
		t.Errorf("expected 1 user in DB, got %d, err: %v", userCount, err)
	}

	var orgCount int
	err = dbConn.QueryRow("SELECT COUNT(*) FROM organizations WHERE name = $1", orgName).Scan(&orgCount)
	if err != nil || orgCount != 1 {
		t.Errorf("expected 1 organization in DB, got %d, err: %v", orgCount, err)
	}

	var membershipCount int
	err = dbConn.QueryRow("SELECT COUNT(*) FROM memberships WHERE user_id = $1 AND org_id = $2 AND role = 'admin'", regResp.UserId, regResp.OrgId).Scan(&membershipCount)
	if err != nil || membershipCount != 1 {
		t.Errorf("expected 1 membership record, got %d, err: %v", membershipCount, err)
	}

	// 4. Query the accounts table via AccountService client (authenticated using the registration token!)
	// Wait, we need to pass the registration token in the metadata context!
	tokenCtx := authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{
		OrgId:  regResp.OrgId,
		UserId: regResp.UserId,
		Role:   "admin",
	})
	// Inject authorization header
	authHeaderCtx := metadata.NewOutgoingContext(tokenCtx, metadata.Pairs("authorization", "Bearer "+regResp.Token))

	listResp, err := accountClient.ListAccounts(authHeaderCtx, &pb.ListAccountsRequest{
		Context: &pb.OrgContext{
			OrgId:  regResp.OrgId,
			UserId: regResp.UserId,
			Role:   "admin",
		},
		TypeFilter: pb.AccountType_ACCOUNT_TYPE_UNSPECIFIED,
	})
	if err != nil {
		t.Fatalf("ListAccounts failed: %v", err)
	}

	// Assert exactly 13 IFRS accounts are seeded
	if len(listResp.Accounts) != 13 {
		t.Errorf("expected exactly 13 seeded accounts, got %d", len(listResp.Accounts))
	}

	// Verify details of a couple of seeded accounts
	cashFound := false
	for _, acc := range listResp.Accounts {
		if acc.Code == "1000" && acc.Name == "Cash & Cash Equivalents" && acc.Type == pb.AccountType_ACCOUNT_TYPE_ASSET {
			cashFound = true
		}
	}
	if !cashFound {
		t.Error("Cash & Cash Equivalents (1000) account was not found or has incorrect properties")
	}

	// 5. Test Login flow
	loginResp, err := authClient.Login(ctx, &pb.LoginRequest{
		Email:    email,
		Password: password,
	})
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if loginResp.Token == "" {
		t.Error("expected non-empty token from Login")
	}

	// Validate login token
	valResp, err := authClient.ValidateToken(ctx, &pb.ValidateTokenRequest{
		Token: loginResp.Token,
	})
	if err != nil || !valResp.Valid {
		t.Errorf("expected token to be valid, got valid=%v, err=%v", valResp.Valid, err)
	}
	if valResp.Context.OrgId != regResp.OrgId || valResp.Context.UserId != regResp.UserId {
		t.Errorf("expected token claims to match login state, got %+v", valResp.Context)
	}
}
