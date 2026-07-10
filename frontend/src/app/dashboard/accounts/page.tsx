'use client';

import React, { useEffect, useState } from "react";
import Layout from "@/components/Layout";
import AccountTree from "@/components/AccountTree";
import Modal from "@/components/Modal";
import { apiRequest } from "@/lib/api";
import { buildAccountTree } from "@/lib/tree";
import { Account, AccountNode, AccountType } from "@/lib/types";

export default function AccountsPage() {
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [tree, setTree] = useState<AccountNode[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [showCreateModal, setShowCreateModal] = useState(false);

  // Form State for creating a new account
  const [newCode, setNewCode] = useState("");
  const [newName, setNewName] = useState("");
  const [newType, setNewType] = useState<AccountType>(AccountType.ACCOUNT_TYPE_ASSET);
  const [newParentId, setNewParentId] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function loadAccounts() {
    setLoading(true);
    setError("");
    try {
      const resp = await apiRequest<{ accounts: Account[] }>("GET", "/api/v1/accounts");
      const data = resp?.accounts || [];
      setAccounts(data);
      setTree(buildAccountTree(data));
    } catch (err: any) {
      setError(err.message || "Failed to retrieve accounts list.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    loadAccounts();
  }, []);

  const handleSeedAccounts = async () => {
    setLoading(true);
    setError("");
    try {
      await apiRequest("POST", "/api/v1/accounts/seed", {});
      await loadAccounts();
    } catch (err: any) {
      setError(err.message || "Failed to seed default accounts.");
      setLoading(false);
    }
  };

  const handleCreateAccount = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setSubmitting(true);

    try {
      await apiRequest("POST", "/api/v1/accounts", {
        account: {
          code: newCode,
          name: newName,
          type: newType,
          parentId: newParentId || undefined,
        },
      });

      // Reset form & reload
      setNewCode("");
      setNewName("");
      setNewType(AccountType.ACCOUNT_TYPE_ASSET);
      setNewParentId("");
      setShowCreateModal(false);
      await loadAccounts();
    } catch (err: any) {
      setError(err.message || "Failed to create account node.");
    } finally {
      setSubmitting(false);
    }
  };

  const handleDeleteAccount = async (id: string) => {
    if (!confirm("Are you sure you want to delete this account? This action checks safety constraints.")) {
      return;
    }
    setError("");
    try {
      await apiRequest("DELETE", `/api/v1/accounts/${id}`);
      await loadAccounts();
    } catch (err: any) {
      setError(err.message || "Failed to delete account node.");
    }
  };

  return (
    <Layout>
      <div style={{ maxWidth: "900px" }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: "20px" }}>
          <div>
            <h2 className="dashboard-title gradient-text">Chart of Accounts</h2>
            <p className="dashboard-subtitle">Manage organization accounts and hierarchical structures</p>
          </div>
          <div style={{ display: "flex", gap: "10px" }}>
            <button onClick={handleSeedAccounts} className="btn btn-secondary">
              Seed Templates
            </button>
            <button onClick={() => setShowCreateModal(true)} className="btn btn-primary">
              Add Account
            </button>
          </div>
        </div>

        {error && <div className="alert-banner">{error}</div>}

        {loading ? (
          <div style={{ padding: "40px 0", color: "hsl(var(--text-muted))" }}>Loading accounts tree...</div>
        ) : tree.length === 0 ? (
          <div className="report-card" style={{ textAlign: "center", padding: "40px" }}>
            <p style={{ color: "hsl(var(--text-muted))", marginBottom: "20px" }}>No accounts found in this organization context.</p>
            <button onClick={handleSeedAccounts} className="btn btn-primary">
              Seed Default IFRS Accounts
            </button>
          </div>
        ) : (
          <AccountTree tree={tree} onDeleteAccount={handleDeleteAccount} />
        )}

        {/* Create Account Modal */}
        <Modal
          isOpen={showCreateModal}
          onClose={() => setShowCreateModal(false)}
          title="Create Account Node"
        >
          <form onSubmit={handleCreateAccount}>
            <div className="form-group">
              <label className="form-label">Account Code (IFRS Reference)</label>
              <input
                type="text"
                required
                className="form-control"
                value={newCode}
                onChange={(e) => setNewCode(e.target.value)}
                placeholder="e.g. 1010"
              />
            </div>

            <div className="form-group">
              <label className="form-label">Account Name</label>
              <input
                type="text"
                required
                className="form-control"
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                placeholder="e.g. Petty Cash"
              />
            </div>

            <div className="form-group">
              <label className="form-label">Account Type</label>
              <select
                className="form-control"
                value={newType}
                onChange={(e) => setNewType(e.target.value as AccountType)}
              >
                <option value={AccountType.ACCOUNT_TYPE_ASSET}>Asset</option>
                <option value={AccountType.ACCOUNT_TYPE_LIABILITY}>Liability</option>
                <option value={AccountType.ACCOUNT_TYPE_EQUITY}>Equity</option>
                <option value={AccountType.ACCOUNT_TYPE_REVENUE}>Revenue</option>
                <option value={AccountType.ACCOUNT_TYPE_EXPENSE}>Expense</option>
              </select>
            </div>

            <div className="form-group">
              <label className="form-label">Parent Account (Optional)</label>
              <select
                className="form-control"
                value={newParentId}
                onChange={(e) => setNewParentId(e.target.value)}
              >
                <option value="">No Parent (Root)</option>
                {accounts.map((acc) => (
                  <option key={acc.id} value={acc.id}>
                    [{acc.code}] {acc.name}
                  </option>
                ))}
              </select>
            </div>

            <button type="submit" disabled={submitting} className="btn btn-primary" style={{ width: "100%" }}>
              {submitting ? "Saving..." : "Create Account"}
            </button>
          </form>
        </Modal>
      </div>
    </Layout>
  );
}
