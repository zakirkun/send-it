"use client";

import { VisualBuilderStoTab } from "@/components/VisualBuilderStoTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function VisualBuilderStoPage() {
  const { apiKey } = useConsole();
  return <VisualBuilderStoTab apiKey={apiKey} />;
}
