import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Next Gen Accounting Dashboard",
  description: "Multi-Tenant Double-Entry Ledger System built on gRPC and Next.js",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
