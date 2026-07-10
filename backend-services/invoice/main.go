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

	"github.com/mydungeon/self-accounting-microservices/backend-services/invoice/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/invoice/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/invoice/server"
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

	repo := db.NewPostgresInvoiceRepository(dbConn)
	validator := domain.NewInvoiceValidator()

	ledgerSvcAddr := os.Getenv("LEDGER_SERVICE_ADDR")
	if ledgerSvcAddr == "" {
		ledgerSvcAddr = "localhost:50053"
	}
	ledgerConn, err := grpc.NewClient(ledgerSvcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to connect to ledger-service: %v", err)
	}
	defer ledgerConn.Close()
	ledgerClient := pb.NewLedgerServiceClient(ledgerConn)
	poster := server.NewGrpcLedgerPoster(ledgerClient, dbConn)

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

	lis, err := net.Listen("tcp", ":50054")
	if err != nil {
		log.Fatalf("failed to listen on port 50054: %v", err)
	}

	s := grpc.NewServer(
		grpc.UnaryInterceptor(interceptor.UnaryServerInterceptor()),
		grpc.StreamInterceptor(interceptor.StreamServerInterceptor()),
	)
	invoiceServer := server.NewInvoiceServer(dbConn, repo, validator, poster)
	pb.RegisterInvoiceServiceServer(s, invoiceServer)

	fmt.Println("Invoice Service running on port :50054")
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve gRPC server: %v", err)
	}
}
