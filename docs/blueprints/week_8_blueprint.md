# Architectural Blueprint: Week 8 — API Gateway (REST/HTTP Bridge via grpc-gateway)

This blueprint defines the technical specification for the Week 8 milestone of the **Self-Accounting Microservices** project. It specifies the monorepo workspace directory tree, Protobuf contract annotations, Go server implementation for `api-gateway`, Custom Header Matching, CORS Middleware, and Swagger/OpenAPI setup under the **Option B** layout.

---

## 1. Project Directory Layout (Option B Extensions)

This directory map extends the Option B workspace layout to include all files created or modified during the Week 8 implementation phase.

```text
. (Workspace Root)
├── go.work                                             # Go workspace (UPDATED: includes ./backend-services/api-gateway)
├── proto/                                              # Protocol Buffer definitions and CLI configs
│   ├── buf.yaml
│   ├── buf.gen.yaml                                    # UPDATED: added openapiv2 generation
│   └── accounting/
│       └── v1/
│           ├── core.proto
│           ├── ledger.proto                            # UPDATED: added http options
│           ├── account.proto                           # UPDATED: added http options
│           ├── auth.proto                              # UPDATED: added http options
│           ├── invoice.proto                           # UPDATED: added http options
│           ├── expense.proto                           # UPDATED: added http options
│           └── reporting.proto                         # UPDATED: added http options
├── backend-services/                                   # Go microservices root directory
│   ├── api-gateway/                                    # NEW: API Gateway microservice
│   │   ├── go.mod                                      # Module descriptor
│   │   ├── main.go                                     # Gateway server bootstrap, multiplexer and routes
│   │   ├── cors.go                                     # CORS middleware wrapper
│   │   └── main_test.go                                # Integration HTTP/REST test suite
```

---

## 2. Protobuf Service Annotations

We will annotate existing proto files to register HTTP REST path bindings. 

### 2.1 Auth Service (`proto/accounting/v1/auth.proto`)
Add annotations to map Auth operations:
```protobuf
import "google/api/annotations.proto";

service AuthService {
  rpc Register (RegisterRequest) returns (RegisterResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/register"
      body: "user"
    };
  }
  rpc Login (LoginRequest) returns (LoginResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/login"
      body: "*"
    };
  }
  rpc ValidateToken (ValidateTokenRequest) returns (ValidateTokenResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/validate"
      body: "*"
    };
  }
  rpc SwitchOrg (SwitchOrgRequest) returns (SwitchOrgResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/switch-org"
      body: "*"
    };
  }
}
```

### 2.2 Ledger Service (`proto/accounting/v1/ledger.proto`)
```protobuf
import "google/api/annotations.proto";

service LedgerService {
  rpc CreateJournalEntry (CreateJournalEntryRequest) returns (CreateJournalEntryResponse) {
    option (google.api.http) = {
      post: "/api/v1/ledger/entries"
      body: "entry"
    };
  }
  rpc WatchJournalEntries (WatchJournalEntriesRequest) returns (stream WatchJournalEntriesResponse) {
    option (google.api.http) = {
      get: "/api/v1/ledger/entries"
    };
  }
}
```

### 2.3 Account Service (`proto/accounting/v1/account.proto`)
```protobuf
import "google/api/annotations.proto";

service AccountService {
  rpc CreateAccount (CreateAccountRequest) returns (CreateAccountResponse) {
    option (google.api.http) = {
      post: "/api/v1/accounts"
      body: "account"
    };
  }
  rpc GetAccount (GetAccountRequest) returns (GetAccountResponse) {
    option (google.api.http) = {
      get: "/api/v1/accounts/{id}"
    };
  }
  rpc UpdateAccount (UpdateAccountRequest) returns (UpdateAccountResponse) {
    option (google.api.http) = {
      put: "/api/v1/accounts/{id}"
      body: "account"
    };
  }
  rpc DeleteAccount (DeleteAccountRequest) returns (DeleteAccountResponse) {
    option (google.api.http) = {
      delete: "/api/v1/accounts/{id}"
    };
  }
  rpc ListAccounts (ListAccountsRequest) returns (ListAccountsResponse) {
    option (google.api.http) = {
      get: "/api/v1/accounts"
    };
  }
}
```

### 2.4 Invoice Service (`proto/accounting/v1/invoice.proto`)
```protobuf
import "google/api/annotations.proto";

service InvoiceService {
  rpc CreateInvoice (CreateInvoiceRequest) returns (CreateInvoiceResponse) {
    option (google.api.http) = {
      post: "/api/v1/invoices"
      body: "invoice"
    };
  }
  rpc GetInvoice (GetInvoiceRequest) returns (GetInvoiceResponse) {
    option (google.api.http) = {
      get: "/api/v1/invoices/{id}"
    };
  }
  rpc UpdateInvoice (UpdateInvoiceRequest) returns (UpdateInvoiceResponse) {
    option (google.api.http) = {
      put: "/api/v1/invoices/{id}"
      body: "invoice"
    };
  }
  rpc PayInvoice (PayInvoiceRequest) returns (PayInvoiceResponse) {
    option (google.api.http) = {
      post: "/api/v1/invoices/{id}/pay"
      body: "*"
    };
  }
  rpc ListInvoices (ListInvoicesRequest) returns (ListInvoicesResponse) {
    option (google.api.http) = {
      get: "/api/v1/invoices"
    };
  }
}
```

### 2.5 Expense Service (`proto/accounting/v1/expense.proto`)
```protobuf
import "google/api/annotations.proto";

service ExpenseService {
  rpc CreateBill (CreateBillRequest) returns (CreateBillResponse) {
    option (google.api.http) = {
      post: "/api/v1/bills"
      body: "bill"
    };
  }
  rpc GetBill (GetBillRequest) returns (GetBillResponse) {
    option (google.api.http) = {
      get: "/api/v1/bills/{id}"
    };
  }
  rpc UpdateBill (UpdateBillRequest) returns (UpdateBillResponse) {
    option (google.api.http) = {
      put: "/api/v1/bills/{id}"
      body: "bill"
    };
  }
  rpc PayBill (PayBillRequest) returns (PayBillResponse) {
    option (google.api.http) = {
      post: "/api/v1/bills/{id}/pay"
      body: "*"
    };
  }
  rpc ListBills (ListBillsRequest) returns (ListBillsResponse) {
    option (google.api.http) = {
      get: "/api/v1/bills"
    };
  }
}
```

### 2.6 Reporting Service (`proto/accounting/v1/reporting.proto`)
```protobuf
import "google/api/annotations.proto";

service ReportingService {
  rpc GetTrialBalance (GetTrialBalanceRequest) returns (GetTrialBalanceResponse) {
    option (google.api.http) = {
      get: "/api/v1/reports/trial-balance"
    };
  }
  rpc GetBalanceSheet (GetBalanceSheetRequest) returns (GetBalanceSheetResponse) {
    option (google.api.http) = {
      get: "/api/v1/reports/balance-sheet"
    };
  }
  rpc GetIncomeStatement (GetIncomeStatementRequest) returns (GetIncomeStatementResponse) {
    option (google.api.http) = {
      get: "/api/v1/reports/income-statement"
    };
  }
}
```

---

## 3. Go Server Implementation Blueprint

### 3.1 Metadata Matcher
Create matcher in `main.go` to forward header context properties:
```go
import "github.com/grpc-ecosystem/grpc-gateway/v2/runtime"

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
```

### 3.2 CORS Middleware (`backend-services/api-gateway/cors.go`)
Provide CORS wrappers returning 200 OK on preflights:
```go
package main

import (
	"net/http"
)

func withCORS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, x-service-token")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		h.ServeHTTP(w, r)
	})
}
```

### 3.3 Bootstrap logic (`backend-services/api-gateway/main.go`)
```go
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func run() error {
	ctx := context.Background()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	mux := runtime.NewServeMux(
		runtime.WithMetadata(customHeaderMatcher),
	)

	opts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}

	// Read endpoints from env
	authAddr := os.Getenv("AUTH_SERVICE_ADDR")
	if authAddr == "" { authAddr = "localhost:50050" }
	ledgerAddr := os.Getenv("LEDGER_SERVICE_ADDR")
	if ledgerAddr == "" { ledgerAddr = "localhost:50051" }
	accountAddr := os.Getenv("ACCOUNT_SERVICE_ADDR")
	if accountAddr == "" { accountAddr = "localhost:50052" }
	invoiceAddr := os.Getenv("INVOICE_SERVICE_ADDR")
	if invoiceAddr == "" { invoiceAddr = "localhost:50053" }
	expenseAddr := os.Getenv("EXPENSE_SERVICE_ADDR")
	if expenseAddr == "" { expenseAddr = "localhost:50054" }
	reportingAddr := os.Getenv("REPORTING_SERVICE_ADDR")
	if reportingAddr == "" { reportingAddr = "localhost:50056" }

	// Register Handlers
	if err := pb.RegisterAuthServiceHandlerFromEndpoint(ctx, mux, authAddr, opts); err != nil {
		return err
	}
	if err := pb.RegisterLedgerServiceHandlerFromEndpoint(ctx, mux, ledgerAddr, opts); err != nil {
		return err
	}
	if err := pb.RegisterAccountServiceHandlerFromEndpoint(ctx, mux, accountAddr, opts); err != nil {
		return err
	}
	if err := pb.RegisterInvoiceServiceHandlerFromEndpoint(ctx, mux, invoiceAddr, opts); err != nil {
		return err
	}
	if err := pb.RegisterExpenseServiceHandlerFromEndpoint(ctx, mux, expenseAddr, opts); err != nil {
		return err
	}
	if err := pb.RegisterReportingServiceHandlerFromEndpoint(ctx, mux, reportingAddr, opts); err != nil {
		return err
	}

	// Serve Swagger JSON
	httpMux := http.NewServeMux()
	httpMux.Handle("/", withCORS(mux))
	httpMux.HandleFunc("/swagger.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/json")
		http.ServeFile(w, r, "../../proto/gen/openapiv2/accounting/v1/apidocs.swagger.json")
	})

	log.Println("API Gateway listening on HTTP port :8080")
	return http.ListenAndServe(":8080", httpMux)
}
```

---

## 4. Swagger/OpenAPI Generation Setup (`proto/buf.gen.yaml`)

We will update the `buf.gen.yaml` plugin configuration to execute Swagger JSON generation:

```yaml
version: v1
plugins:
  - plugin: go
    out: ..
    opt: paths=source_relative
  - plugin: go-grpc
    out: ..
    opt: paths=source_relative
  - plugin: grpc-gateway
    out: ..
    opt: paths=source_relative
  - plugin: openapiv2
    out: gen/openapiv2
    opt:
      - json_names_for_fields=true
      - merge_slash_route=true
      - logtostderr=true
```

Executing `buf generate` will output the file:
`proto/gen/openapiv2/accounting/v1/apidocs.swagger.json` which merges all endpoint details.
