'use client';

import React, { useEffect, useState } from "react";
import Layout from "@/components/Layout";
import { apiRequest } from "@/lib/api";
import { Account, Invoice, InvoiceLine, InvoiceStatus } from "@/lib/types";

export default function InvoicesPage() {
  const [invoices, setInvoices] = useState<Invoice[]>([]);
  const [revenueAccounts, setRevenueAccounts] = useState<Account[]>([]);
  const [cashAccounts, setCashAccounts] = useState<Account[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [showPayModal, setShowPayModal] = useState(false);
  const [selectedInvoice, setSelectedInvoice] = useState<Invoice | null>(null);

  // Form State for creating Invoice
  const [customerId, setCustomerId] = useState("");
  const [issueDate, setIssueDate] = useState("");
  const [dueDate, setDueDate] = useState("");
  const [lines, setLines] = useState<InvoiceLine[]>([
    { description: "", quantity: 1, unitPrice: { units: 0, nanos: 0 }, accountId: "" }
  ]);
  const [submitting, setSubmitting] = useState(false);

  // Form State for Payment
  const [payAmount, setPayAmount] = useState("");
  const [payDate, setPayDate] = useState("");
  const [cashAccountId, setCashAccountId] = useState("");
  const [paying, setPaying] = useState(false);

  async function loadData() {
    setLoading(true);
    setError("");
    try {
      const invList = await apiRequest<Invoice[]>("GET", "/api/v1/invoices");
      setInvoices(invList || []);

      const accounts = await apiRequest<Account[]>("GET", "/api/v1/accounts");
      // Filter revenue accounts (type: REVENUE) and cash accounts (type: ASSET)
      setRevenueAccounts(accounts.filter(a => a.type === "ACCOUNT_TYPE_REVENUE"));
      setCashAccounts(accounts.filter(a => a.type === "ACCOUNT_TYPE_ASSET"));
    } catch (err: any) {
      setError(err.message || "Failed to retrieve invoice logs.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    loadData();
  }, []);

  const handleAddLine = () => {
    setLines([...lines, { description: "", quantity: 1, unitPrice: { units: 0, nanos: 0 }, accountId: "" }]);
  };

  const handleRemoveLine = (index: number) => {
    if (lines.length === 1) return;
    setLines(lines.filter((_, i) => i !== index));
  };

  const handleLineChange = (index: number, key: keyof InvoiceLine, val: any) => {
    const updated = [...lines];
    if (key === "unitPrice") {
      updated[index].unitPrice = { units: Number(val), nanos: 0, currencyCode: "USD" };
    } else if (key === "quantity") {
      updated[index].quantity = Number(val);
    } else {
      updated[index] = { ...updated[index], [key]: val };
    }
    setLines(updated);
  };

  const handleCreateInvoice = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setSubmitting(true);

    try {
      // Find an account code (string) matching the selected accounts dropdowns
      const formattedLines = lines.map(l => ({
        description: l.description,
        quantity: l.quantity,
        unitPrice: l.unitPrice,
        accountId: l.accountId, // Target account ID/code
      }));

      // Validate lines are filled
      if (formattedLines.some(l => !l.accountId || !l.description)) {
        throw new Error("All line items must have a description and account code.");
      }

      await apiRequest("POST", "/api/v1/invoices", {
        invoice: {
          customerId,
          issueDate: issueDate ? new Date(issueDate).toISOString() : undefined,
          dueDate: dueDate ? new Date(dueDate).toISOString() : undefined,
          lines: formattedLines,
        },
      });

      // Reset Form
      setCustomerId("");
      setIssueDate("");
      setDueDate("");
      setLines([{ description: "", quantity: 1, unitPrice: { units: 0, nanos: 0 }, accountId: "" }]);
      setShowCreateModal(false);
      await loadData();
    } catch (err: any) {
      setError(err.message || "Failed to issue new invoice.");
    } finally {
      setSubmitting(false);
    }
  };

  const openPaymentModal = (invoice: Invoice) => {
    setSelectedInvoice(invoice);
    setPayAmount(String(invoice.amount?.units || ""));
    setPayDate(new Date().toISOString().split("T")[0]);
    // Find default Cash account ("1000") in cashAccounts list
    const defCash = cashAccounts.find(a => a.code === "1000");
    setCashAccountId(defCash?.id || "");
    setShowPayModal(true);
  };

  const handlePayInvoice = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedInvoice?.id) return;
    setError("");
    setPaying(true);

    try {
      await apiRequest("POST", `/api/v1/invoices/${selectedInvoice.id}/pay`, {
        id: selectedInvoice.id,
        paymentAmount: { units: Number(payAmount), nanos: 0, currencyCode: "USD" },
        paymentDate: payDate ? new Date(payDate).toISOString() : undefined,
        cashAccountId: cashAccountId || undefined,
      });

      setShowPayModal(false);
      setSelectedInvoice(null);
      await loadData();
    } catch (err: any) {
      setError(err.message || "Failed to record invoice payment.");
    } finally {
      setPaying(false);
    }
  };

  return (
    <Layout>
      <div style={{ maxWidth: "1000px" }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: "20px" }}>
          <div>
            <h2 className="dashboard-title gradient-text">Accounts Receivable</h2>
            <p className="dashboard-subtitle">Manage customer invoices and payment collections</p>
          </div>
          <button onClick={() => setShowCreateModal(true)} className="btn btn-primary">
            Create Invoice
          </button>
        </div>

        {error && <div className="alert-banner">{error}</div>}

        {loading ? (
          <div style={{ padding: "40px 0", color: "hsl(var(--text-muted))" }}>Loading invoices ledger...</div>
        ) : invoices.length === 0 ? (
          <div className="report-card" style={{ textAlign: "center", padding: "40px" }}>
            <p style={{ color: "hsl(var(--text-muted))", marginBottom: "20px" }}>No customer invoices found.</p>
            <button onClick={() => setShowCreateModal(true)} className="btn btn-primary">
              Issue Your First Invoice
            </button>
          </div>
        ) : (
          <div className="table-responsive">
            <table className="premium-table">
              <thead>
                <tr>
                  <th>Customer</th>
                  <th>Issue Date</th>
                  <th>Due Date</th>
                  <th>Total Amount</th>
                  <th>Status</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                {invoices.map((inv) => (
                  <tr key={inv.id}>
                    <td style={{ fontWeight: 500 }}>{inv.customerId}</td>
                    <td>{inv.issueDate ? new Date(inv.issueDate).toLocaleDateString() : "-"}</td>
                    <td>{inv.dueDate ? new Date(inv.dueDate).toLocaleDateString() : "-"}</td>
                    <td style={{ fontWeight: 600 }}>${inv.amount?.units || 0}.00</td>
                    <td>
                      <span className={`badge-${inv.status?.toLowerCase().replace("invoice_status_", "")}`} style={{ fontSize: "11px", fontWeight: "600", padding: "3px 8px", borderRadius: "4px", backgroundColor: "rgba(255,255,255,0.05)" }}>
                        {inv.status?.replace("INVOICE_STATUS_", "")}
                      </span>
                    </td>
                    <td>
                      {inv.status === InvoiceStatus.INVOICE_STATUS_ISSUED && (
                        <button onClick={() => openPaymentModal(inv)} className="btn btn-primary btn-sm">
                          Record Payment
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {/* Create Invoice Modal */}
        {showCreateModal && (
          <div className="modal-overlay">
            <div className="modal-container" style={{ maxWidth: "750px" }}>
              <div className="modal-header">
                <h3 className="modal-title">Issue Customer Invoice</h3>
                <button onClick={() => setShowCreateModal(false)} className="btn btn-secondary btn-sm">Close</button>
              </div>

              <form onSubmit={handleCreateInvoice}>
                <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr 1fr", gap: "16px" }}>
                  <div className="form-group">
                    <label className="form-label">Customer ID / Name</label>
                    <input
                      type="text"
                      required
                      className="form-control"
                      value={customerId}
                      onChange={(e) => setCustomerId(e.target.value)}
                      placeholder="e.g. Cust-99"
                    />
                  </div>
                  <div className="form-group">
                    <label className="form-label">Issue Date</label>
                    <input
                      type="date"
                      required
                      className="form-control"
                      value={issueDate}
                      onChange={(e) => setIssueDate(e.target.value)}
                    />
                  </div>
                  <div className="form-group">
                    <label className="form-label">Due Date</label>
                    <input
                      type="date"
                      required
                      className="form-control"
                      value={dueDate}
                      onChange={(e) => setDueDate(e.target.value)}
                    />
                  </div>
                </div>

                <div style={{ marginTop: "16px", marginBottom: "8px" }}>
                  <span className="form-label">Line Items</span>
                </div>

                {lines.map((line, idx) => (
                  <div key={idx} style={{ display: "grid", gridTemplateColumns: "2fr 2fr 1fr 1fr auto", gap: "10px", alignItems: "center", marginBottom: "10px" }}>
                    <input
                      type="text"
                      required
                      placeholder="Description"
                      className="form-control"
                      value={line.description}
                      onChange={(e) => handleLineChange(idx, "description", e.target.value)}
                    />
                    <select
                      className="form-control"
                      required
                      value={line.accountId}
                      onChange={(e) => handleLineChange(idx, "accountId", e.target.value)}
                    >
                      <option value="">Select Account</option>
                      {revenueAccounts.map(acc => (
                        <option key={acc.id} value={acc.id}>
                          [{acc.code}] {acc.name}
                        </option>
                      ))}
                    </select>
                    <input
                      type="number"
                      required
                      min="1"
                      className="form-control"
                      value={line.quantity}
                      onChange={(e) => handleLineChange(idx, "quantity", e.target.value)}
                    />
                    <input
                      type="number"
                      required
                      min="0"
                      placeholder="Price"
                      className="form-control"
                      value={line.unitPrice.units}
                      onChange={(e) => handleLineChange(idx, "unitPrice", e.target.value)}
                    />
                    <button type="button" onClick={() => handleRemoveLine(idx)} className="btn btn-danger btn-sm">
                      X
                    </button>
                  </div>
                ))}

                <button type="button" onClick={handleAddLine} className="btn btn-secondary btn-sm" style={{ marginTop: "8px", marginBottom: "24px" }}>
                  Add Line Item
                </button>

                <button type="submit" disabled={submitting} className="btn btn-primary" style={{ width: "100%" }}>
                  {submitting ? "Submitting Invoice..." : "Issue Invoice"}
                </button>
              </form>
            </div>
          </div>
        )}

        {/* Payment Recording Modal */}
        {showPayModal && selectedInvoice && (
          <div className="modal-overlay">
            <div className="modal-container">
              <div className="modal-header">
                <h3 className="modal-title">Record Invoice Payment</h3>
                <button onClick={() => setShowPayModal(false)} className="btn btn-secondary btn-sm">Close</button>
              </div>

              <form onSubmit={handlePayInvoice}>
                <div className="form-group">
                  <label className="form-label">Payment Amount (USD)</label>
                  <input
                    type="number"
                    required
                    className="form-control"
                    value={payAmount}
                    onChange={(e) => setPayAmount(e.target.value)}
                  />
                </div>

                <div className="form-group">
                  <label className="form-label">Payment Date</label>
                  <input
                    type="date"
                    required
                    className="form-control"
                    value={payDate}
                    onChange={(e) => setPayDate(e.target.value)}
                  />
                </div>

                <div className="form-group">
                  <label className="form-label">Cash Asset Account</label>
                  <select
                    className="form-control"
                    required
                    value={cashAccountId}
                    onChange={(e) => setCashAccountId(e.target.value)}
                  >
                    <option value="">Select Cash Account</option>
                    {cashAccounts.map(acc => (
                      <option key={acc.id} value={acc.id}>
                        [{acc.code}] {acc.name}
                      </option>
                    ))}
                  </select>
                </div>

                <button type="submit" disabled={paying} className="btn btn-primary" style={{ width: "100%" }}>
                  {paying ? "Recording Collection..." : "Execute Payment"}
                </button>
              </form>
            </div>
          </div>
        )}
      </div>
    </Layout>
  );
}
