"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { SecurityCenterPanel } from "@/components/admin/SecurityCenterPanel";

export default function AdminSecurityPage() {
  const { token, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:security:read"
      titleEn="Security Policy, Sessions & FIDO2 Passkeys"
      titleId="Kebijakan Keamanan, Sesi & Passkey FIDO2"
    >
      <SecurityCenterPanel token={token} mode="security" onStepUpRequired={openStepUpModal} />
    </AdminPageFrame>
  );
}
