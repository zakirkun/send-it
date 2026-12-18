"use client";

import { StreamsActivityTab } from "@/components/StreamsActivityTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function StreamsActivityPage() {
  const { apiKey } = useConsole();
  return <StreamsActivityTab apiKey={apiKey} />;
}
