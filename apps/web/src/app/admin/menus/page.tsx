"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { MenuBuilderPanel } from "@/components/admin/MenuBuilderPanel";

export default function AdminMenusPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:rbac:read"
      titleEn="Dynamic Server-Driven Menu Builder"
      titleId="Pembuat Menu Dinamis (SDUI)"
    >
      <MenuBuilderPanel
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
