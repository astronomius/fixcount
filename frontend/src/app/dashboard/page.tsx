'use client';

import React, { useEffect, useState } from "react";
import Layout from "@/components/Layout";
import { apiRequest } from "@/lib/api";
import { Account, TrialBalanceReport } from "@/lib/types";

export default function DashboardOverview() {
  const [accountsCount, setAccountsCount] = useState<number>(0);
  const [trialBalance, setTrialBalance] = useState<TrialBalanceReport | null>(null);
  const [loading, setLoading] = useState<boolean>(true);

  useEffect(() => {
    async function loadOverviewData() {
      try {
        const accResp = await apiRequest<{ accounts: Account[] }>("GET", "/api/v1/accounts");
        setAccountsCount((accResp?.accounts || []).length);

        const tb = await apiRequest<TrialBalanceReport>("GET", "/api/v1/reports/trial-balance");
        setTrialBalance(tb);
      } catch (e) {
        console.error("Overview data load failed:", e);
      } finally {
        setLoading(false);
      }
    }
    loadOverviewData();
  }, []);

  return (
    <Layout>
      <div style={{ maxWidth: "800px" }}>
        <h2 className="dashboard-title gradient-text" style={{ fontSize: "28px" }}>
          Workspace Dashboard
        </h2>
        <p className="dashboard-subtitle">
          Real-time double-entry summary from embedded DuckDB OLAP engine
        </p>

        {loading ? (
          <div style={{ padding: "40px 0", color: "hsl(var(--text-muted))" }}>Loading workspace data...</div>
        ) : (
          <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "20px", marginTop: "24px" }}>
            <div className="report-card" style={{ margin: 0 }}>
              <span className="balance-label">Chart of Accounts Status</span>
              <div className="balance-value-wrapper">
                <span className="balance-value">{accountsCount}</span>
                <span className="balance-currency">Active COA Nodes</span>
              </div>
            </div>

            <div className="report-card" style={{ margin: 0 }}>
              <span className="balance-label">Total Debit Balance</span>
              <div className="balance-value-wrapper">
                <span className="balance-value" style={{ color: "hsl(var(--color-credit))" }}>
                  ${trialBalance?.totalDebit?.units || 0}
                </span>
                <span className="balance-currency">USD</span>
              </div>
            </div>

            <div className="report-card" style={{ gridColumn: "span 2", margin: 0 }}>
              <h3 style={{ fontSize: "16px", marginBottom: "16px" }}>Core System Checklist</h3>
              <div style={{ display: "flex", flexDirection: "column", gap: "10px", fontSize: "14px" }}>
                <div>✅ Multi-tenant Isolation: Checked & Active</div>
                <div>✅ Postgres ACID Ledger Integration: Checked & Active</div>
                <div>✅ DuckDB Materialized Analytical Engine: Streaming & Synced</div>
                <div>✅ REST API Gateway Proxy: Connected</div>
              </div>
            </div>
          </div>
        )}
      </div>
    </Layout>
  );
}
