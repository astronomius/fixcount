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
		http.ServeFile(w, r, "../../proto/gen/openapiv2/apidocs.swagger.json")
	})
	httpMux.HandleFunc("/swagger/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		html := `<!DOCTYPE html>
		<html lang="en">
		<head>
			<meta charset="UTF-8">
			<title>Antigravity API Swagger UI</title>
			<link rel="stylesheet" type="text/css" href="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui.css" />
			<style>
				html { box-sizing: border-box; overflow: -moz-scrollbars-vertical; overflow-y: scroll; }
				*, *:before, *:after { box-sizing: inherit; }
				body { margin: 0; background: #fafafa; }
			</style>
		</head>
		<body>
			<div id="swagger-ui"></div>
			<script src="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui-bundle.js" charset="UTF-8"></script>
			<script src="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui-standalone-preset.js" charset="UTF-8"></script>
			<script>
				window.onload = function() {
					const ui = SwaggerUIBundle({
						url: "/swagger.json",
						dom_id: '#swagger-ui',
						deepLinking: true,
						presets: [
							SwaggerUIBundle.presets.apis,
							SwaggerUIStandalonePreset
						],
						plugins: [
							SwaggerUIBundle.plugins.DownloadUrl
						],
						layout: "StandaloneLayout"
					});
					window.ui = ui;
				};
			</script>
		</body>
		</html>`
		fmt.Fprint(w, html)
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
