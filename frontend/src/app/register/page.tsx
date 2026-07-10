'use client';

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { apiRequest } from "@/lib/api";

export default function RegisterPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [orgName, setOrgName] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);

    try {
      // 1. Register User and Tenant Org
      const regResp = await apiRequest<{ token: string; user_id: string; org_id: string }>(
        "POST",
        "/api/v1/auth/register",
        {
          email,
          password,
          org_name: orgName,
        }
      );

      // Save token temporarily to authorize the seed call
      localStorage.setItem("token", regResp.token);

      // 2. Trigger default accounts seeding
      try {
        await apiRequest("POST", "/api/v1/accounts/seed", {});
      } catch (seedErr: any) {
        // Log seeding error but don't prevent user from viewing the dashboard
        console.error("Failed to seed default accounts:", seedErr);
      }

      router.push("/dashboard");
    } catch (err: any) {
      setError(err.message || "Registration failed. Try again.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div style={{ minHeight: "100vh", display: "flex", alignItems: "center", justifyContent: "center", padding: "20px" }}>
      <div className="premium-card">
        <h1 className="dashboard-title gradient-text">Create Account</h1>
        <p className="dashboard-subtitle">Register your business and seed IFRS accounts</p>

        {error && <div className="alert-banner">{error}</div>}

        <form onSubmit={handleSubmit}>
          <div className="form-group">
            <label className="form-label">Email Address</label>
            <input
              type="email"
              required
              className="form-control"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="name@company.com"
            />
          </div>

          <div className="form-group">
            <label className="form-label">Password</label>
            <input
              type="password"
              required
              className="form-control"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="Min. 8 characters"
            />
          </div>

          <div className="form-group">
            <label className="form-label">Company Name</label>
            <input
              type="text"
              required
              className="form-control"
              value={orgName}
              onChange={(e) => setOrgName(e.target.value)}
              placeholder="Acme Corporation"
            />
          </div>

          <button type="submit" disabled={loading} className="btn btn-primary" style={{ width: "100%" }}>
            {loading ? "Seeding Account..." : "Register & Start"}
          </button>
        </form>

        <p style={{ marginTop: "20px", fontSize: "13px", color: "hsl(var(--text-muted))", textAlign: "center" }}>
          Already registered?{" "}
          <Link href="/login" style={{ color: "hsl(var(--color-accent))", fontWeight: "600", textDecoration: "none" }}>
            Sign In
          </Link>
        </p>
      </div>
    </div>
  );
}
