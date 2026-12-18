"use client";

import { MailboxesTab } from "@/components/MailboxesTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function MailboxesPage() {
  const { apiKey } = useConsole();
  return <MailboxesTab apiKey={apiKey} />;
}
