"use client";

import { EnterpriseTab } from "@/components/EnterpriseTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function EnterprisePage() {
  const { apiKey } = useConsole();
  return <EnterpriseTab apiKey={apiKey} />;
}
