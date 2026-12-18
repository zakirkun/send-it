"use client";

import { EngagementPrefsTab } from "@/components/EngagementPrefsTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function ContactsPrefsPage() {
  const { apiKey } = useConsole();
  return <EngagementPrefsTab apiKey={apiKey} />;
}
