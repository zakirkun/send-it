"use client";

import { DeliverabilityTab } from "@/components/DeliverabilityTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function DeliverabilityPage() {
  const { apiKey } = useConsole();
  return <DeliverabilityTab apiKey={apiKey} />;
}
