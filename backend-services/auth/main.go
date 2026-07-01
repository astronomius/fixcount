package main

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	_ "github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/mydungeon/self-accounting-microservices/backend-services/auth/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/auth/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/auth/server"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func main() {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "host=localhost port=5432 user=ledger_svc_user password=ledger_secure_password dbname=accounting_ledger sslmode=disable"
	}

	dbConn, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer dbConn.Close()

	dbConn.SetMaxOpenConns(25)
	dbConn.SetMaxIdleConns(25)
	dbConn.SetConnMaxLifetime(5 * time.Minute)

	if err := dbConn.Ping(); err != nil {
		log.Printf("Warning: database not reachable yet: %v", err)
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Fatalf("CRITICAL: JWT_SECRET environment variable is not configured")
	}

	// Bcrypt cost 10 for production/local, keeps registration fast but secure
	crypto := domain.NewBcryptHMACCryptoManager(jwtSecret, 24*time.Hour, 10)

	accountSvcAddr := os.Getenv("ACCOUNT_SERVICE_ADDR")
	if accountSvcAddr == "" {
		accountSvcAddr = "localhost:50052"
	}

	var accountClient pb.AccountServiceClient
	if accountSvcAddr != "none" {
		conn, err := grpc.NewClient(accountSvcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			log.Fatalf("failed to connect to account-service: %v", err)
		}
		defer conn.Close()
		accountClient = pb.NewAccountServiceClient(conn)
	}

	authConn, err := grpc.NewClient("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to connect to auth-service for interceptor: %v", err)
	}
	defer authConn.Close()
	authClient := pb.NewAuthServiceClient(authConn)

	interceptor := authinterceptor.NewAuthInterceptor(authClient, []string{
		"/accounting.v1.AuthService/Register",
		"/accounting.v1.AuthService/Login",
		"/accounting.v1.AuthService/ValidateToken",
	})

	repo := db.NewPostgresAuthRepository(dbConn)
	authServer := server.NewAuthServer(repo, crypto, accountClient)

	lis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("failed to listen on port 50051: %v", err)
	}

	s := grpc.NewServer(
		grpc.UnaryInterceptor(interceptor.UnaryServerInterceptor()),
		grpc.StreamInterceptor(interceptor.StreamServerInterceptor()),
	)
	pb.RegisterAuthServiceServer(s, authServer)

	fmt.Println("Auth Service running on port :50051")
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve gRPC server: %v", err)
	}
}
