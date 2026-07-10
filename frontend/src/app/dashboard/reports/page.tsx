'use client';

import React, { useEffect, useState } from "react";
import Layout from "@/components/Layout";
import { apiRequest } from "@/lib/api";
import { BalanceSheetReport, FinancialNode, IncomeStatementReport, TrialBalanceReport } from "@/lib/types";

type TabType = "tb" | "bs" | "is";

export default function ReportsPage() {
  const [activeTab, setActiveTab] = useState<TabType>("tb");
  const [trialBalance, setTrialBalance] = useState<TrialBalanceReport | null>(null);
  const [balanceSheet, setBalanceSheet] = useState<BalanceSheetReport | null>(null);
  const [incomeStatement, setIncomeStatement] = useState<IncomeStatementReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Response wrapper types from grpc-gateway (snake_case)
  type TrialBalanceResponse = { trial_balance: TrialBalanceReport };
  type BalanceSheetResponse = { balance_sheet: BalanceSheetReport };
  type IncomeStatementResponse = { income_statement: IncomeStatementReport };

  async function loadReport(tab: TabType) {
    setLoading(true);
    setError("");
    try {
      if (tab === "tb") {
        const resp = await apiRequest<TrialBalanceResponse>("GET", "/api/v1/reports/trial-balance");
        setTrialBalance(resp.trial_balance);
      } else if (tab === "bs") {
        const resp = await apiRequest<BalanceSheetResponse>("GET", "/api/v1/reports/balance-sheet");
        setBalanceSheet(resp.balance_sheet);
      } else if (tab === "is") {
        const resp = await apiRequest<IncomeStatementResponse>("GET", "/api/v1/reports/income-statement");
        setIncomeStatement(resp.income_statement);
      }
    } catch (err: any) {
      setError(err.message || "Failed to retrieve report data from DuckDB.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    loadReport(activeTab);
  }, [activeTab]);

  // Recursive renderer for financial hierarchy nodes (BS / IS)
  const renderReportNode = (node: FinancialNode, depth: number = 0) => {
    if (!node || (!node.accountCode && !node.accountName)) return null;

    const hasChildren = node.children && node.children.length > 0;
    const balanceVal = node.balance?.units || 0;

    return (
      <React.Fragment key={`${node.accountCode}-${node.accountName}`}>
        <div className={`report-line ${depth === 0 ? "report-line-header" : ""}`} style={{ paddingLeft: `${depth * 20 + 16}px`, gridTemplateColumns: "120px 1fr 180px" }}>
          <span style={{ fontFamily: "monospace", color: "hsl(var(--text-muted))" }}>{node.accountCode}</span>
          <span style={{ fontWeight: depth === 0 ? 700 : 500 }}>{node.accountName}</span>
          <span style={{ textAlign: "right", fontWeight: 600 }}>${balanceVal}.00</span>
        </div>
        {hasChildren && node.children.map(child => renderReportNode(child, depth + 1))}
      </React.Fragment>
    );
  };

  return (
    <Layout>
      <div style={{ maxWidth: "1000px" }}>
        <div>
          <h2 className="dashboard-title gradient-text">DuckDB Financial Reports</h2>
          <p className="dashboard-subtitle">Real-time financial statement aggregates generated on DuckDB read-model</p>
        </div>

        <div className="reports-tab-container">
          <button
            onClick={() => setActiveTab("tb")}
            className={`tab-btn ${activeTab === "tb" ? "active" : ""}`}
          >
            Trial Balance
          </button>
          <button
            onClick={() => setActiveTab("bs")}
            className={`tab-btn ${activeTab === "bs" ? "active" : ""}`}
          >
            Balance Sheet
          </button>
          <button
            onClick={() => setActiveTab("is")}
            className={`tab-btn ${activeTab === "is" ? "active" : ""}`}
          >
            Income Statement
          </button>
        </div>

        {error && <div className="alert-banner">{error}</div>}

        {loading ? (
          <div style={{ padding: "40px 0", color: "hsl(var(--text-muted))" }}>Aggregating financial lines...</div>
        ) : (
          <div className="report-card">
            {/* TRIAL BALANCE TAB */}
            {activeTab === "tb" && trialBalance && (
              <div>
                <div className="report-header">
                  <h3>Trial Balance Report</h3>
                  <span style={{ fontSize: "12px", color: "hsl(var(--text-muted))" }}>Consolidated double-entry audit sheet</span>
                </div>

                {/* Headers */}
                <div className="report-line report-line-header">
                  <span>Code</span>
                  <span>Account Name</span>
                  <span style={{ textAlign: "right" }}>Debit</span>
                  <span style={{ textAlign: "right" }}>Credit</span>
                </div>

                {/* Rows */}
                {(trialBalance.items || []).map((item) => (
                  <div key={item.accountCode} className="report-line">
                    <span style={{ fontFamily: "monospace", color: "hsl(var(--text-muted))" }}>{item.accountCode}</span>
                    <span>{item.accountName}</span>
                    <span style={{ textAlign: "right", color: item.debitAmount?.units ? "hsl(var(--color-credit))" : "inherit" }}>
                      {item.debitAmount?.units ? `$${item.debitAmount.units}.00` : "-"}
                    </span>
                    <span style={{ textAlign: "right", color: item.creditAmount?.units ? "hsl(var(--color-debit))" : "inherit" }}>
                      {item.creditAmount?.units ? `$${item.creditAmount.units}.00` : "-"}
                    </span>
                  </div>
                ))}

                {/* Bottom Summary */}
                <div className="report-line report-line-summary">
                  <span>-</span>
                  <span>Total Trial Balance Summary</span>
                  <span style={{ textAlign: "right", color: "hsl(var(--color-credit))" }}>
                    ${trialBalance.totalDebit?.units || 0}.00
                  </span>
                  <span style={{ textAlign: "right", color: "hsl(var(--color-debit))" }}>
                    ${trialBalance.totalCredit?.units || 0}.00
                  </span>
                </div>
              </div>
            )}

            {/* BALANCE SHEET TAB */}
            {activeTab === "bs" && balanceSheet && (
              <div>
                <div className="report-header">
                  <h3>Balance Sheet Statement</h3>
                  <span style={{ fontSize: "12px", color: "hsl(var(--text-muted))" }}>Snapshot of financial position (Assets = Liabilities + Equity)</span>
                </div>

                {/* Indented recursive hierarchies */}
                {renderReportNode(balanceSheet.assets, 0)}
                <div style={{ margin: "16px 0" }}></div>
                {renderReportNode(balanceSheet.liabilities, 0)}
                <div style={{ margin: "16px 0" }}></div>
                {renderReportNode(balanceSheet.equity, 0)}

                {/* Bottom Checks */}
                <div style={{ marginTop: "32px", borderTop: "2px solid rgba(255,255,255,0.05)", paddingTop: "16px" }}>
                  <div className="report-line report-line-summary" style={{ gridTemplateColumns: "1fr auto" }}>
                    <span>Net Assets (Assets - Liabilities)</span>
                    <span style={{ color: "hsl(var(--color-credit))" }}>${balanceSheet.netAssets?.units || 0}.00</span>
                  </div>
                </div>
              </div>
            )}

            {/* INCOME STATEMENT TAB */}
            {activeTab === "is" && incomeStatement && (
              <div>
                <div className="report-header">
                  <h3>Income Statement</h3>
                  <span style={{ fontSize: "12px", color: "hsl(var(--text-muted))" }}>Trading summary of Revenues vs Expenses</span>
                </div>

                {renderReportNode(incomeStatement.revenue, 0)}
                <div style={{ margin: "16px 0" }}></div>
                {renderReportNode(incomeStatement.expense, 0)}

                {/* Net Profit / Loss */}
                <div style={{ marginTop: "32px", borderTop: "2px solid rgba(255,255,255,0.05)", paddingTop: "16px" }}>
                  <div className="report-line report-line-summary" style={{ gridTemplateColumns: "1fr auto" }}>
                    <span>Net Income / Profit for the Period</span>
                    <span style={{ color: "hsl(var(--color-credit))" }}>${incomeStatement.netIncome?.units || 0}.00</span>
                  </div>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </Layout>
  );
}
