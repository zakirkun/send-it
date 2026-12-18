"use client";

import { CoachAlertsSdkTab } from "@/components/CoachAlertsSdkTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function CoachAlertsSdkPage() {
  const { apiKey } = useConsole();
  return <CoachAlertsSdkTab apiKey={apiKey} />;
}
