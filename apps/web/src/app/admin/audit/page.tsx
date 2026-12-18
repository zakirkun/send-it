"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { SecurityCenterPanel } from "@/components/admin/SecurityCenterPanel";

export default function AdminAuditPage() {
  const { token, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:audit:read"
      titleEn="Platform SHA-256 Audit Chain"
      titleId="Rantai Audit SHA-256 Platform"
    >
      <SecurityCenterPanel token={token} mode="audit" onStepUpRequired={openStepUpModal} />
    </AdminPageFrame>
  );
}
