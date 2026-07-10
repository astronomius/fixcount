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

	"github.com/mydungeon/self-accounting-microservices/backend-services/account/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/account/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/account/server"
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

	repo := db.NewPostgresAccountRepository(dbConn)
	validator := domain.NewAccountValidator(repo)
	seeder := domain.NewAccountSeeder(repo)

	authSvcAddr := os.Getenv("AUTH_SERVICE_ADDR")
	if authSvcAddr == "" {
		authSvcAddr = "localhost:50051"
	}
	authConn, err := grpc.NewClient(authSvcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to connect to auth-service: %v", err)
	}
	defer authConn.Close()
	authClient := pb.NewAuthServiceClient(authConn)

	interceptor := authinterceptor.NewAuthInterceptor(authClient, nil)

	lis, err := net.Listen("tcp", ":50052")
	if err != nil {
		log.Fatalf("failed to listen on port 50052: %v", err)
	}

	s := grpc.NewServer(
		grpc.UnaryInterceptor(interceptor.UnaryServerInterceptor()),
		grpc.StreamInterceptor(interceptor.StreamServerInterceptor()),
	)
	accountServer := server.NewAccountServer(repo, validator, seeder)
	pb.RegisterAccountServiceServer(s, accountServer)

	fmt.Println("Account Service running on port :50052")
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve gRPC server: %v", err)
	}
}
