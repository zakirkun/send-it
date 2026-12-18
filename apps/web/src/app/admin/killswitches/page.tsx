"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { KillSwitchFlagsPanel } from "@/components/admin/KillSwitchFlagsPanel";

export default function AdminKillSwitchesPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:killswitch:read"
      titleEn="Kill Switches, Feature Flags & Quota Overrides"
      titleId="Kill Switch, Feature Flag & Override Kuota"
    >
      <KillSwitchFlagsPanel
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
