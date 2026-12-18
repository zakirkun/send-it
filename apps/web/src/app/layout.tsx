import type { Metadata } from "next";
import { I18nProvider } from "@/lib/i18n";
import "./globals.css";

export const metadata: Metadata = {
  title: "Send-It — Trust-First Email API, Anti-Fraud Guard & Native Linux MTA",
  description:
    "Transactional and Broadcast Email SaaS with real-time 4-Layer Anti-Fraud Guard, Email Verifier, Hybrid KumoMTA Delivery, and Indonesian IDR/e-Faktur + UU PDP compliance.",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-screen antialiased">
        <I18nProvider>{children}</I18nProvider>
      </body>
    </html>
  );
}
