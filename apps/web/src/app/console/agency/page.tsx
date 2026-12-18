"use client";

import { AgencyInboundTab } from "@/components/AgencyInboundTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function AgencyInboundPage() {
  const { apiKey } = useConsole();
  return <AgencyInboundTab apiKey={apiKey} />;
}
