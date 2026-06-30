package main

import (
	"testing"
)

func TestDuckDBPerformance(t *testing.T) {
	metrics, err := RunBenchmark("")
	if err != nil {
		t.Fatalf("failed to run DuckDB benchmark: %v", err)
	}

	t.Logf("Trial Balance execution: %d ms", metrics.TrialBalanceMillis)
	t.Logf("P&L execution: %d ms", metrics.PandLMillis)

	// Enforce latency threshold < 100ms
	if metrics.TrialBalanceMillis >= 100 {
		t.Errorf("Trial Balance aggregation query took %d ms, which exceeds the 100ms threshold", metrics.TrialBalanceMillis)
	}

	if metrics.PandLMillis >= 100 {
		t.Errorf("P&L query took %d ms, which exceeds the 100ms threshold", metrics.PandLMillis)
	}
}
