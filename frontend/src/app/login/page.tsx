'use client';

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { apiRequest } from "@/lib/api";

export default function LoginPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);

    try {
      const resp = await apiRequest<{ token: string }>("POST", "/api/v1/auth/login", {
        email,
        password,
      });

      localStorage.setItem("token", resp.token);
      router.push("/dashboard");
    } catch (err: any) {
      setError(err.message || "Failed to authenticate credentials");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div style={{ minHeight: "100vh", display: "flex", alignItems: "center", justifyContent: "center", padding: "20px" }}>
      <div className="premium-card">
        <h1 className="dashboard-title gradient-text">Sign In</h1>
        <p className="dashboard-subtitle">Access your multi-tenant accounting workspace</p>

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
              placeholder="••••••••"
            />
          </div>

          <button type="submit" disabled={loading} className="btn btn-primary" style={{ width: "100%" }}>
            {loading ? "Authenticating..." : "Sign In"}
          </button>
        </form>

        <p style={{ marginTop: "20px", fontSize: "13px", color: "hsl(var(--text-muted))", textAlign: "center" }}>
          Don't have an account?{" "}
          <Link href="/register" style={{ color: "hsl(var(--color-accent))", fontWeight: "600", textDecoration: "none" }}>
            Register Now
          </Link>
        </p>
      </div>
    </div>
  );
}
