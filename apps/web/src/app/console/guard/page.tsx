"use client";

import { GuardOpsTab } from "@/components/GuardOpsTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function GuardOpsPage() {
  const { apiKey } = useConsole();
  return <GuardOpsTab apiKey={apiKey} />;
}
