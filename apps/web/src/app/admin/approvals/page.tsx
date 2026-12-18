"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { ApprovalsPanel } from "@/components/admin/ApprovalsPanel";

export default function AdminApprovalsPage() {
  const { token, user, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:approvals:read"
      titleEn="Maker-Checker Four-Eyes Approvals"
      titleId="Persetujuan Four-Eyes (Maker-Checker)"
    >
      <ApprovalsPanel
        token={token}
        currentAdminEmail={user?.email ?? ""}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
