"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { TenantTracePanel } from "@/components/admin/TenantTracePanel";

export default function AdminTracePage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:trace:read"
      titleEn="Global Message Trace & Webhook DLQ"
      titleId="Lacak Pesan Global & DLQ Webhook"
    >
      <TenantTracePanel
        token={token}
        mode="trace"
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
