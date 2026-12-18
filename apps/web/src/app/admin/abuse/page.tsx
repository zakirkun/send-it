"use client";

import { AbuseDeskPanel } from "@/components/admin/AbuseDeskPanel";
import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";

export default function AdminAbusePage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:guard:read"
      titleEn="Abuse Desk & Global Quarantine"
      titleId="Meja Abuse & Karantina Global"
    >
      <AbuseDeskPanel
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
