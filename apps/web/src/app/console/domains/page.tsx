"use client";

import { DomainsTab } from "@/components/DomainsTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function DomainsPage() {
  const { apiKey } = useConsole();
  return <DomainsTab apiKey={apiKey} />;
}
