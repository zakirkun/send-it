"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { PrivacyIncidentPanel } from "@/components/admin/PrivacyIncidentPanel";

export default function AdminPrivacyPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:privacy:read"
      titleEn="UU PDP Breaches, DSAR, Legal Holds & Status"
      titleId="Insiden UU PDP, DSAR, Legal Hold & Status"
    >
      <PrivacyIncidentPanel
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
