"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { TenantTracePanel } from "@/components/admin/TenantTracePanel";

export default function AdminTenantsPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:tenants:read"
      titleEn="Tenants 360° & JIT Impersonation"
      titleId="Tenant 360° & Impersonasi JIT"
    >
      <TenantTracePanel
        token={token}
        mode="tenants"
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
