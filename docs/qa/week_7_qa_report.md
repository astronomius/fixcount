# Week 7 QA Validation Report

## Executive Summary
This report summarizes the QA execution results for the Week 7 milestone. All test suites, formatting, and linting checks were run successfully, confirming the stability of the **Reporting Service**, DuckDB materialized read model, streaming sync worker catch-up, and tree rollup algorithms.

All tests passed with zero failures.

---

## Run Metadata
- **Date/Time**: 2026-07-01 15:47:44 UTC+7
- **Environment**: macOS (Local Development)
- **Go Version**: `go 1.25.1`
- **Database**: DuckDB (In-Memory Read Model)
- **Protocol Buffers Compiler**: `buf v1.x`
- **Execution Script**: [scripts/validate_week_7.sh](file:///Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices/scripts/validate_week_7.sh)

---

## Detailed Verification Results

| Target Check / Test Suite | Command / Path | Status | Details |
| :--- | :--- | :---: | :--- |
| **Buf Lint** | `buf lint` inside `/proto` | **PASS** | Protobuf definitions adhere to API standards. |
| **Buf Format** | `buf format --diff` inside `/proto` | **PASS** | Protobuf definitions are formatted properly. |
| **Reporting Domain Unit Tests** | `go test -v ./backend-services/reporting/domain/...` | **PASS** | Evaluates tree rollup logic, accounting equation validations, currency/scale mismatch detections, and trial balance / balance sheet creation. |
| **Reporting Integration Tests** | `go test -v ./backend-services/reporting/tests/...` | **PASS** | Evaluates sync worker streaming checkpoints catch-up resilience, RLS tenant isolation in DuckDB read models, and Performance SLAs (100k entries query and rollup in under 100ms threshold). |

---

## Test Execution Log Output

```text
=============================================
Week 7 Verification Script
Project Root: /Users/agimalgipari/Documents/mydungeon/interviews/self-accounting-microservices
=============================================

--- Running buf lint inside /proto ---
✅ buf lint passed

--- Running buf format --diff inside /proto ---
✅ buf format --diff passed

--- Running reporting domain tests (tree rollup algorithms) ---
=== RUN   TestValidateCurrencyAndScale
=== RUN   TestValidateCurrencyAndScale/matching_currency_and_scale
=== RUN   TestValidateCurrencyAndScale/mismatched_currency
=== RUN   TestValidateCurrencyAndScale/mismatched_scale
=== RUN   TestValidateCurrencyAndScale/empty_balances
--- PASS: TestValidateCurrencyAndScale (0.00s)
    --- PASS: TestValidateCurrencyAndScale/matching_currency_and_scale (0.00s)
    --- PASS: TestValidateCurrencyAndScale/mismatched_currency (0.00s)
    --- PASS: TestValidateCurrencyAndScale/mismatched_scale (0.00s)
    --- PASS: TestValidateCurrencyAndScale/empty_balances (0.00s)
=== RUN   TestBuildTrialBalance
--- PASS: TestBuildTrialBalance (0.00s)
=== RUN   TestTreeRollupLogicAndAccountingEquation
--- PASS: TestTreeRollupLogicAndAccountingEquation (0.00s)
PASS
ok  	github.com/mydungeon/self-accounting-microservices/backend-services/reporting/domain	0.907s
✅ reporting domain tests passed

--- Running reporting integration tests (checkpoints, isolation, SLAs) ---
=== RUN   TestCheckpointCatchUpResilience
2026/07/01 15:47:43 SyncWorker starting subscription connecting to 127.0.0.1:59975...
2026/07/01 15:47:43 SyncWorker checkpoint loaded. Starting after ID: ""
2026/07/01 15:47:43 SyncWorker subscription ended with error: context canceled. Retrying in 10ms...
2026/07/01 15:47:43 SyncWorker starting subscription connecting to 127.0.0.1:59975...
2026/07/01 15:47:43 SyncWorker checkpoint loaded. Starting after ID: "entry-2"
2026/07/01 15:47:43 SyncWorker subscription ended with error: context canceled. Retrying in 10ms...
--- PASS: TestCheckpointCatchUpResilience (0.72s)
=== RUN   TestRLSDataIsolation
--- PASS: TestRLSDataIsolation (0.02s)
=== RUN   TestPerformanceSLA
2026/07/01 15:47:44 SLA Performance: executed query and rollup on 100k entries in 21.245959ms
--- PASS: TestPerformanceSLA (0.50s)
PASS
ok  	github.com/mydungeon/self-accounting-microservices/backend-services/reporting/tests	2.304s
✅ reporting integration tests passed

=============================================
🎉 All Week 7 verification checks passed successfully!
```

---

## Conclusion
The Week 7 milestone is fully verified. The tree rollup algorithms correctly validate currency scales and confirm the accounting equation holds across nested financial nodes. Streaming worker catch-up checkpoints are resilient under disconnections, and row-level security tenant isolation prevents data leakage between organizations. Finally, performance query latency on DuckDB is highly optimized, resolving 100k journal entries in ~21ms (well within the 100ms SLA).
