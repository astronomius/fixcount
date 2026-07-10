# Architectural Blueprint: Week 10 — End-to-End Integration & Demo Validation

This blueprint defines the E2E directory map, Swagger UI CDN template handler, E2E Go seeder payload and assertions architecture, and E2E automation script health-probe flows for the **Week 10 Milestone** of the **Next-Gen Accounting Platform**.

---

## 1. Directory Structure

All E2E validation scripts reside under the root directory:

```text
. (Workspace Root)
├── scripts/
│   ├── seed_demo.go                    # NEW: Go seeder and REST assertion program
│   ├── validate_week_10.sh             # NEW: Automated E2E dev server and seeder runner
│   └── start_dev.sh                    # Process controller launcher
└── backend-services/
    └── api-gateway/
        └── main.go                     # UPDATED: Serve Swagger UI at /swagger/
```

---

## 2. Swagger UI Integration Handler

We will add a Swagger UI page at `/swagger/` in `backend-services/api-gateway/main.go`. It will render an HTML page loading Swagger UI JS/CSS from `unpkg.com` and target the gateway's `/swagger.json` endpoint:

```go
// Add this route handler to main.go inside the run() function:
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
```

---

## 3. E2E Seeder & Assertion Rules (`scripts/seed_demo.go`)

The Go program will run the following transactions sequence via standard REST API calls to the Gateway (`http://localhost:8080`):

```mermaid
sequenceDiagram
    participant Seeder as seed_demo.go
    participant Gateway as API Gateway (8080)
    
    Note over Seeder,Gateway: 1. Setup Tenant Alpha & Beta
    Seeder->>Gateway: POST /api/v1/auth/register (Alpha)
    Gateway-->>Seeder: Return Token Alpha & OrgId Alpha
    Seeder->>Gateway: POST /api/v1/accounts/seed (Alpha)
    
    Seeder->>Gateway: POST /api/v1/auth/register (Beta)
    Gateway-->>Seeder: Return Token Beta & OrgId Beta
    Seeder->>Gateway: POST /api/v1/accounts/seed (Beta)
    
    Note over Seeder,Gateway: 2. Record Alpha Transactions
    Seeder->>Gateway: POST /api/v1/invoices (Alpha) -> Invoice $10,000 (Revenue account "4000")
    Seeder->>Gateway: POST /api/v1/invoices/{id}/pay (Alpha) -> Pay $6,000 (Cash account "1000")
    Seeder->>Gateway: POST /api/v1/bills (Alpha) -> Bill $3,000 (Expense account "5200")
    Seeder->>Gateway: POST /api/v1/bills/{id}/pay (Alpha) -> Pay $3,000 (Cash account "1000")
    
    Note over Seeder,Gateway: 3. Record Beta Transactions
    Seeder->>Gateway: POST /api/v1/invoices (Beta) -> Invoice $20,000
    Seeder->>Gateway: POST /api/v1/invoices/{id}/pay (Beta) -> Pay $20,000
    
    Note over Seeder,Gateway: 4. Assert Trial Balance & Isolation
    Seeder->>Gateway: GET /api/v1/reports/trial-balance (with Token Alpha)
    Gateway-->>Seeder: Return Trial Balance Alpha (debit = credit = $16,000)
    Seeder->>Gateway: GET /api/v1/reports/balance-sheet (with Token Alpha)
    Gateway-->>Seeder: Return Balance Sheet Alpha (Cash = $3,000, Net Assets = $7,000)
    
    Seeder->>Gateway: GET /api/v1/reports/trial-balance (GET Alpha's report with Token Beta)
    Gateway-->>Seeder: Expect 403 Forbidden / Data Leaks check (Verify RLS)
```

---

## 4. E2E Automation Health Probe Flow (`scripts/validate_week_10.sh`)

To avoid test races, the validation shell script must check port bindings before starting the seeder:

```bash
# Wait for the API Gateway port to become reachable (timeout after 15 seconds)
TIMEOUT=15
COUNTER=0
echo "--> Waiting for API Gateway (http://localhost:8080) to bind..."
until curl -s http://localhost:8080/swagger.json >/dev/null; do
    sleep 1
    COUNTER=$((COUNTER + 1))
    if [ $COUNTER -ge $TIMEOUT ]; then
        echo "❌ Timeout waiting for API Gateway to boot."
        exit 1
    fi
done
echo "✅ API Gateway is healthy. Starting E2E seeder."
```
