"use client";

import { SandboxInboxTab } from "@/components/SandboxInboxTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function SandboxInboxPage() {
  const { apiKey, refreshStatus } = useConsole();
  return <SandboxInboxTab apiKey={apiKey} onActivityChange={() => void refreshStatus()} />;
}
