"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { RbacManagerPanel } from "@/components/admin/RbacManagerPanel";

export default function AdminRbacPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:rbac:read"
      titleEn="Dynamic RBAC Roles & Staff Accounts"
      titleId="Peran RBAC Dinamis & Akun Staf"
    >
      <RbacManagerPanel
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
