'use client';

import React, { useEffect, useState } from "react";
import Layout from "@/components/Layout";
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

  // Collapsed state map: key is account ID, value is boolean (true if collapsed)
  const [collapsedMap, setCollapsedMap] = useState<{ [id: string]: boolean }>({});

  async function loadAccounts() {
    setLoading(true);
    setError("");
    try {
      const data = await apiRequest<Account[]>("GET", "/api/v1/accounts");
      setAccounts(data || []);
      setTree(buildAccountTree(data || []));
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

  const toggleCollapse = (id: string) => {
    setCollapsedMap((prev) => ({
      ...prev,
      [id]: !prev[id],
    }));
  };

  // Recursive Tree Node Renderer
  const renderTreeNode = (node: AccountNode, depth: number = 0) => {
    const isCollapsed = collapsedMap[node.id];
    const hasChildren = node.children && node.children.length > 0;

    return (
      <div key={node.id} className="tree-node-container" style={{ margin: "2px 0" }}>
        <div className="tree-node" style={{ paddingLeft: `${depth * 16}px` }}>
          <div style={{ display: "flex", alignItems: "center", gap: "6px" }}>
            {hasChildren ? (
              <span className="tree-toggle" onClick={() => toggleCollapse(node.id)}>
                {isCollapsed ? "▶" : "▼"}
              </span>
            ) : (
              <span style={{ width: "18px", display: "inline-block" }}></span>
            )}
            <span style={{ fontFamily: "monospace", color: "hsl(var(--text-muted))" }}>
              [{node.code}]
            </span>
            <span style={{ fontWeight: 500 }}>{node.name}</span>
            <span className={`badge-${node.type.toLowerCase().replace("account_type_", "")}`} style={{ fontSize: "10px", padding: "2px 6px", borderRadius: "4px", backgroundColor: "rgba(255,255,255,0.05)", marginLeft: "8px" }}>
              {node.type.replace("ACCOUNT_TYPE_", "")}
            </span>
          </div>

          <button onClick={() => handleDeleteAccount(node.id)} className="btn btn-danger btn-sm" style={{ padding: "2px 6px", fontSize: "10px" }}>
            Delete
          </button>
        </div>

        {hasChildren && !isCollapsed && (
          <div className="tree-node-wrapper">
            {node.children.map((child) => renderTreeNode(child, depth + 1))}
          </div>
        )}
      </div>
    );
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
          <div className="report-card">
            {tree.map((root) => renderTreeNode(root, 0))}
          </div>
        )}

        {/* Create Account Modal */}
        {showCreateModal && (
          <div className="modal-overlay">
            <div className="modal-container">
              <div className="modal-header">
                <h3 className="modal-title">Create Account Node</h3>
                <button onClick={() => setShowCreateModal(false)} className="btn btn-secondary btn-sm">Close</button>
              </div>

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
            </div>
          </div>
        )}
      </div>
    </Layout>
  );
}
