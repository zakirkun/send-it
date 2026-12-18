"use client";

import { VerifierBillingTab } from "@/components/VerifierBillingTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function VerifierBillingPage() {
  const { apiKey } = useConsole();
  return <VerifierBillingTab apiKey={apiKey} />;
}
