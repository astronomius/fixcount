import React from "react";

export default function Home() {
  return (
    <div className="premium-card">
      <h1 className="dashboard-title gradient-text">
        Next Gen Accounting
      </h1>
      <p className="dashboard-subtitle">
        Multi-Tenant Double-Entry Ledger System
      </p>

      {/* Tenancy Context (OrgContext representation) */}
      <div className="tenant-container">
        <div className="tenant-row">
          <span className="tenant-label">Organization ID</span>
          <span className="tenant-value-mono">org_7e3a9c12</span>
        </div>
        <div className="tenant-row">
          <span className="tenant-label">Role Context</span>
          <span className="tenant-value-accent">ROLE_ADMIN</span>
        </div>
      </div>

      {/* Account Balance (Money representation) */}
      <div className="balance-container">
        <span className="balance-label">
          Consolidated Trial Balance
        </span>
        <div className="balance-value-wrapper">
          <span className="balance-value">
            $128,450
          </span>
          <span className="balance-currency">.00 USD</span>
        </div>
      </div>

      {/* Transaction lines (EntryLine / JournalEntry representation) */}
      <div className="entries-section">
        <span className="entries-label">
          Recent Journal Entries
        </span>
        <div className="entries-container">
          {/* Debit Line */}
          <div className="entry-row entry-row-debit">
            <div className="account-info">
              <div className="account-name">1000 - Cash & Equivalents</div>
              <div className="account-meta">Asset Account • Debit (Increase)</div>
            </div>
            <div className="amount-container">
              <span className="badge-debit">DR</span>
              <span className="amount-debit-increase">$15,000.00</span>
            </div>
          </div>

          {/* Credit Line */}
          <div className="entry-row entry-row-credit">
            <div className="account-info">
              <div className="account-name">2000 - Accounts Payable</div>
              <div className="account-meta">Liability Account • Credit (Increase)</div>
            </div>
            <div className="amount-container">
              <span className="badge-credit">CR</span>
              <span className="amount-credit-increase">$15,000.00</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

