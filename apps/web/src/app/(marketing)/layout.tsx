import React from "react";
import { MarketingFooter } from "@/components/marketing/layout/MarketingFooter";
import { MarketingHeader } from "@/components/marketing/layout/MarketingHeader";

export default function MarketingLayout({ children }: { children: React.ReactNode }) {
  return (
    <div data-surface="marketing" className="flex min-h-screen flex-col">
      <MarketingHeader />
      <main className="flex-1">{children}</main>
      <MarketingFooter />
    </div>
  );
}
