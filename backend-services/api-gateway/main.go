package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func customHeaderMatcher(key string) (string, bool) {
	switch strings.ToLower(key) {
	case "authorization":
		return "authorization", true
	case "x-service-token":
		return "x-service-token", true
	default:
		return runtime.DefaultHeaderMatcher(key)
	}
}

func run() error {
	ctx := context.Background()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	mux := runtime.NewServeMux(
		runtime.WithIncomingHeaderMatcher(customHeaderMatcher),
	)

	opts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}

	authAddr := os.Getenv("AUTH_SERVICE_ADDR")
	if authAddr == "" {
		authAddr = "localhost:50051"
	}
	ledgerAddr := os.Getenv("LEDGER_SERVICE_ADDR")
	if ledgerAddr == "" {
		ledgerAddr = "localhost:50053"
	}
	accountAddr := os.Getenv("ACCOUNT_SERVICE_ADDR")
	if accountAddr == "" {
		accountAddr = "localhost:50052"
	}
	invoiceAddr := os.Getenv("INVOICE_SERVICE_ADDR")
	if invoiceAddr == "" {
		invoiceAddr = "localhost:50054"
	}
	expenseAddr := os.Getenv("EXPENSE_SERVICE_ADDR")
	if expenseAddr == "" {
		expenseAddr = "localhost:50055"
	}
	reportingAddr := os.Getenv("REPORTING_SERVICE_ADDR")
	if reportingAddr == "" {
		reportingAddr = "localhost:50056"
	}

	// Register gRPC Service Handlers
	if err := pb.RegisterAuthServiceHandlerFromEndpoint(ctx, mux, authAddr, opts); err != nil {
		return fmt.Errorf("failed to register auth handler: %w", err)
	}
	if err := pb.RegisterLedgerServiceHandlerFromEndpoint(ctx, mux, ledgerAddr, opts); err != nil {
		return fmt.Errorf("failed to register ledger handler: %w", err)
	}
	if err := pb.RegisterAccountServiceHandlerFromEndpoint(ctx, mux, accountAddr, opts); err != nil {
		return fmt.Errorf("failed to register account handler: %w", err)
	}
	if err := pb.RegisterInvoiceServiceHandlerFromEndpoint(ctx, mux, invoiceAddr, opts); err != nil {
		return fmt.Errorf("failed to register invoice handler: %w", err)
	}
	if err := pb.RegisterExpenseServiceHandlerFromEndpoint(ctx, mux, expenseAddr, opts); err != nil {
		return fmt.Errorf("failed to register expense handler: %w", err)
	}
	if err := pb.RegisterReportingServiceHandlerFromEndpoint(ctx, mux, reportingAddr, opts); err != nil {
		return fmt.Errorf("failed to register reporting handler: %w", err)
	}

	// Configure server mux for serving Swagger files & API routes
	httpMux := http.NewServeMux()
	httpMux.Handle("/", withCORS(mux))
	httpMux.HandleFunc("/swagger.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/json")
		// The path is relative to the working directory when executed
		http.ServeFile(w, r, "../../proto/gen/openapiv2/accounting/v1/apidocs.swagger.json")
	})

	log.Println("API Gateway listening on HTTP port :8080")
	return http.ListenAndServe(":8080", httpMux)
}

func main() {
	flag.Parse()
	if err := run(); err != nil {
		log.Fatalf("API Gateway runtime error: %v", err)
	}
}
