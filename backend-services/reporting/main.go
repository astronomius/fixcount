package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	rdb "github.com/mydungeon/self-accounting-microservices/backend-services/reporting/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/reporting/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/reporting/server"
	"github.com/mydungeon/self-accounting-microservices/backend-services/reporting/worker"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func main() {
	// 1. Initialize DuckDB
	dbConn, err := rdb.InitDB()
	if err != nil {
		log.Fatalf("failed to initialize duckdb: %v", err)
	}
	defer dbConn.Close()

	if err := rdb.SetupSchema(dbConn); err != nil {
		log.Fatalf("failed to setup duckdb schema: %v", err)
	}

	// 2. Setup gRPC clients
	accountSvcAddr := os.Getenv("ACCOUNT_SERVICE_ADDR")
	if accountSvcAddr == "" {
		accountSvcAddr = "localhost:50052"
	}
	accountConn, err := grpc.NewClient(accountSvcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to connect to account-service: %v", err)
	}
	defer accountConn.Close()
	accountClient := pb.NewAccountServiceClient(accountConn)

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

	// 3. Setup sync worker
	ledgerSvcAddr := os.Getenv("LEDGER_SERVICE_ADDR")
	if ledgerSvcAddr == "" {
		ledgerSvcAddr = "localhost:50053"
	}
	orgID := os.Getenv("ORG_ID")

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	syncWorker := worker.NewSyncWorker(dbConn, worker.SyncWorkerConfig{
		OrgID:             orgID,
		LedgerServiceAddr: ledgerSvcAddr,
		BatchSize:         10,
		FlushInterval:     500 * time.Millisecond,
		RetryInitialDelay: 500 * time.Millisecond,
		RetryMaxDelay:     5 * time.Second,
	})
	go syncWorker.Start(workerCtx)

	// 4. Setup gRPC server
	interceptor := authinterceptor.NewAuthInterceptor(authClient, nil)

	lis, err := net.Listen("tcp", ":50056")
	if err != nil {
		log.Fatalf("failed to listen on port 50056: %v", err)
	}

	s := grpc.NewServer(
		grpc.UnaryInterceptor(interceptor.UnaryServerInterceptor()),
		grpc.StreamInterceptor(interceptor.StreamServerInterceptor()),
	)
	rollupEngine := domain.NewTreeRollupEngine()
	reportingServer := server.NewReportingServer(dbConn, rollupEngine, accountClient)
	pb.RegisterReportingServiceServer(s, reportingServer)

	fmt.Println("Reporting Service running on port :50056")
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve gRPC server: %v", err)
	}
}
