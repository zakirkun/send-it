import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Send-It Console — Trust-First Email & Anti-Fraud Guard",
  description: "Transactional + Broadcast Email SaaS with real-time 4-Layer Anti-Fraud, Spam Checker, and Hybrid KumoMTA Delivery.",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-screen antialiased">{children}</body>
    </html>
  );
}
