"use client";

import { TeamOnboardingTab } from "@/components/TeamOnboardingTab";
import { useConsole } from "@/components/console/ConsoleContext";

export default function TeamOnboardingPage() {
  const { apiKey, currentUser, setCustomerSession, logoutCustomer } = useConsole();
  return (
    <TeamOnboardingTab
      apiKey={apiKey}
      currentUser={currentUser}
      onSessionTokenChange={setCustomerSession}
      onLogout={() => void logoutCustomer()}
    />
  );
}
