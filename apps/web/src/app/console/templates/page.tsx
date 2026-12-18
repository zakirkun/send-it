"use client";

import { TemplatesTab } from "@/components/TemplatesTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function TemplatesPage() {
  const { apiKey } = useConsole();
  return <TemplatesTab apiKey={apiKey} />;
}
