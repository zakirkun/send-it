"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { GuardStudioPanel } from "@/components/admin/GuardStudioPanel";

export default function AdminGuardStudioPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:guard_rules:read"
      titleEn="Guard Policy Studio"
      titleId="Studio Kebijakan Guard"
    >
      <GuardStudioPanel
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
