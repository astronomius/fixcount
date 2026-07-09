'use client';

import React, { useEffect, useState } from "react";
import Layout from "@/components/Layout";
import { apiRequest } from "@/lib/api";
import { Account, Bill, BillLine, BillStatus } from "@/lib/types";

export default function BillsPage() {
  const [bills, setBills] = useState<Bill[]>([]);
  const [expenseAccounts, setExpenseAccounts] = useState<Account[]>([]);
  const [cashAccounts, setCashAccounts] = useState<Account[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [showPayModal, setShowPayModal] = useState(false);
  const [selectedBill, setSelectedBill] = useState<Bill | null>(null);

  // Form State for creating Bill
  const [vendorId, setVendorId] = useState("");
  const [billDate, setBillDate] = useState("");
  const [dueDate, setDueDate] = useState("");
  const [lines, setLines] = useState<BillLine[]>([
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
      const billList = await apiRequest<Bill[]>("GET", "/api/v1/bills");
      setBills(billList || []);

      const accounts = await apiRequest<Account[]>("GET", "/api/v1/accounts");
      // Filter expense/asset accounts (for bill purchases) and cash accounts
      setExpenseAccounts(accounts.filter(a => a.type === "ACCOUNT_TYPE_EXPENSE" || a.type === "ACCOUNT_TYPE_ASSET"));
      setCashAccounts(accounts.filter(a => a.type === "ACCOUNT_TYPE_ASSET"));
    } catch (err: any) {
      setError(err.message || "Failed to retrieve bills log.");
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

  const handleLineChange = (index: number, key: keyof BillLine, val: any) => {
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

  const handleCreateBill = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setSubmitting(true);

    try {
      const formattedLines = lines.map(l => ({
        description: l.description,
        quantity: l.quantity,
        unitPrice: l.unitPrice,
        accountId: l.accountId,
      }));

      // Validate lines are filled
      if (formattedLines.some(l => !l.accountId || !l.description)) {
        throw new Error("All line items must have a description and account code.");
      }

      await apiRequest("POST", "/api/v1/bills", {
        bill: {
          vendorId,
          billDate: billDate ? new Date(billDate).toISOString() : undefined,
          dueDate: dueDate ? new Date(dueDate).toISOString() : undefined,
          lines: formattedLines,
        },
      });

      // Reset Form
      setVendorId("");
      setBillDate("");
      setDueDate("");
      setLines([{ description: "", quantity: 1, unitPrice: { units: 0, nanos: 0 }, accountId: "" }]);
      setShowCreateModal(false);
      await loadData();
    } catch (err: any) {
      setError(err.message || "Failed to create vendor bill.");
    } finally {
      setSubmitting(false);
    }
  };

  const openPaymentModal = (bill: Bill) => {
    setSelectedBill(bill);
    setPayAmount(String(bill.amount?.units || ""));
    setPayDate(new Date().toISOString().split("T")[0]);
    const defCash = cashAccounts.find(a => a.code === "1000");
    setCashAccountId(defCash?.id || "");
    setShowPayModal(true);
  };

  const handlePayBill = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedBill?.id) return;
    setError("");
    setPaying(true);

    try {
      await apiRequest("POST", `/api/v1/bills/${selectedBill.id}/pay`, {
        id: selectedBill.id,
        paymentAmount: { units: Number(payAmount), nanos: 0, currencyCode: "USD" },
        paymentDate: payDate ? new Date(payDate).toISOString() : undefined,
        cashAccountId: cashAccountId || undefined,
      });

      setShowPayModal(false);
      setSelectedBill(null);
      await loadData();
    } catch (err: any) {
      setError(err.message || "Failed to record bill payment.");
    } finally {
      setPaying(false);
    }
  };

  return (
    <Layout>
      <div style={{ maxWidth: "1000px" }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: "20px" }}>
          <div>
            <h2 className="dashboard-title gradient-text">Accounts Payable</h2>
            <p className="dashboard-subtitle">Manage supplier bills and payment obligations</p>
          </div>
          <button onClick={() => setShowCreateModal(true)} className="btn btn-primary">
            Create Bill
          </button>
        </div>

        {error && <div className="alert-banner">{error}</div>}

        {loading ? (
          <div style={{ padding: "40px 0", color: "hsl(var(--text-muted))" }}>Loading bills ledger...</div>
        ) : bills.length === 0 ? (
          <div className="report-card" style={{ textAlign: "center", padding: "40px" }}>
            <p style={{ color: "hsl(var(--text-muted))", marginBottom: "20px" }}>No vendor bills found.</p>
            <button onClick={() => setShowCreateModal(true)} className="btn btn-primary">
              Record Your First Vendor Bill
            </button>
          </div>
        ) : (
          <div className="table-responsive">
            <table className="premium-table">
              <thead>
                <tr>
                  <th>Vendor</th>
                  <th>Bill Date</th>
                  <th>Due Date</th>
                  <th>Total Amount</th>
                  <th>Status</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                {bills.map((bill) => (
                  <tr key={bill.id}>
                    <td style={{ fontWeight: 500 }}>{bill.vendorId}</td>
                    <td>{bill.billDate ? new Date(bill.billDate).toLocaleDateString() : "-"}</td>
                    <td>{bill.dueDate ? new Date(bill.dueDate).toLocaleDateString() : "-"}</td>
                    <td style={{ fontWeight: 600 }}>${bill.amount?.units || 0}.00</td>
                    <td>
                      <span className={`badge-${bill.status?.toLowerCase().replace("bill_status_", "")}`} style={{ fontSize: "11px", fontWeight: "600", padding: "3px 8px", borderRadius: "4px", backgroundColor: "rgba(255,255,255,0.05)" }}>
                        {bill.status?.replace("BILL_STATUS_", "")}
                      </span>
                    </td>
                    <td>
                      {bill.status === BillStatus.BILL_STATUS_OPEN && (
                        <button onClick={() => openPaymentModal(bill)} className="btn btn-primary btn-sm">
                          Pay Bill
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {/* Create Bill Modal */}
        {showCreateModal && (
          <div className="modal-overlay">
            <div className="modal-container" style={{ maxWidth: "750px" }}>
              <div className="modal-header">
                <h3 className="modal-title">Record Vendor Bill</h3>
                <button onClick={() => setShowCreateModal(false)} className="btn btn-secondary btn-sm">Close</button>
              </div>

              <form onSubmit={handleCreateBill}>
                <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr 1fr", gap: "16px" }}>
                  <div className="form-group">
                    <label className="form-label">Vendor ID / Name</label>
                    <input
                      type="text"
                      required
                      className="form-control"
                      value={vendorId}
                      onChange={(e) => setVendorId(e.target.value)}
                      placeholder="e.g. Vend-12"
                    />
                  </div>
                  <div className="form-group">
                    <label className="form-label">Bill Date</label>
                    <input
                      type="date"
                      required
                      className="form-control"
                      value={billDate}
                      onChange={(e) => setBillDate(e.target.value)}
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
                      {expenseAccounts.map(acc => (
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
                  {submitting ? "Recording Bill..." : "Record Bill"}
                </button>
              </form>
            </div>
          </div>
        )}

        {/* Payment Recording Modal */}
        {showPayModal && selectedBill && (
          <div className="modal-overlay">
            <div className="modal-container">
              <div className="modal-header">
                <h3 className="modal-title">Record Bill Payment</h3>
                <button onClick={() => setShowPayModal(false)} className="btn btn-secondary btn-sm">Close</button>
              </div>

              <form onSubmit={handlePayBill}>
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
                  {paying ? "Paying Vendor..." : "Execute Payment"}
                </button>
              </form>
            </div>
          </div>
        )}
      </div>
    </Layout>
  );
}
