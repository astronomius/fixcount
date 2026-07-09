'use client';

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";

interface LayoutProps {
  children: React.ReactNode;
}

export default function Layout({ children }: LayoutProps) {
  const pathname = usePathname();
  const router = useRouter();
  const [orgName, setOrgName] = useState<string>("Accounting Org");
  const [orgId, setOrgId] = useState<string>("");

  useEffect(() => {
    const token = localStorage.getItem("token");
    if (!token) {
      router.push("/login");
      return;
    }

    // Decode token claims simple representation
    try {
      const payload = JSON.parse(atob(token.split(".")[1]));
      setOrgId(payload.org_id || "");
      setOrgName(payload.org_name || "My Business Org");
    } catch (e) {
      // Ignored
    }
  }, [router]);

  const handleLogout = () => {
    localStorage.removeItem("token");
    router.push("/login");
  };

  const navItems = [
    { name: "Overview", path: "/dashboard" },
    { name: "Accounts Tree", path: "/dashboard/accounts" },
    { name: "Invoices Ledger", path: "/dashboard/invoices" },
    { name: "Expense Bills", path: "/dashboard/bills" },
    { name: "DuckDB Reports", path: "/dashboard/reports" },
  ];

  return (
    <div className="dashboard-wrapper">
      <header className="dashboard-header">
        <div className="header-logo">
          <span className="logo-text gradient-text">Antigravity Accounting</span>
          <span className="tenant-badge">{orgName} ({orgId.slice(0, 8)})</span>
        </div>
        <button onClick={handleLogout} className="btn btn-danger btn-sm">
          Sign Out
        </button>
      </header>

      <div className="dashboard-content-grid">
        <aside className="dashboard-sidebar">
          <nav className="sidebar-nav">
            {navItems.map((item) => {
              const isActive = pathname === item.path;
              return (
                <Link
                  key={item.path}
                  href={item.path}
                  className={`nav-link ${isActive ? "active" : ""}`}
                >
                  {item.name}
                </Link>
              );
            })}
          </nav>
        </aside>

        <main className="dashboard-main-area">
          {children}
        </main>
      </div>
    </div>
  );
}
