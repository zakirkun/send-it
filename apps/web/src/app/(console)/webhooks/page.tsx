"use client";

import { WebhooksKeysTab } from "@/components/WebhooksKeysTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function WebhooksKeysPage() {
  const { apiKey } = useConsole();
  return <WebhooksKeysTab apiKey={apiKey} />;
}
