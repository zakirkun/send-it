"use client";

import { BroadcastsTab } from "@/components/BroadcastsTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function BroadcastsPage() {
  const { apiKey } = useConsole();
  return <BroadcastsTab apiKey={apiKey} />;
}
