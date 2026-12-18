"use client";

import { AdminDomainsTab } from "@/components/AdminDomainsTab";
import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";

export default function AdminDomainsPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:domains:read"
      titleEn="Domain Approvals & DNS Review"
      titleId="Persetujuan Domain & Tinjauan DNS"
    >
      <AdminDomainsTab
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
