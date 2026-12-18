"use client";

import { FinOpsSiemMcpTab } from "@/components/FinOpsSiemMcpTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function FinOpsSiemMcpPage() {
  const { apiKey } = useConsole();
  return <FinOpsSiemMcpTab apiKey={apiKey} />;
}
