"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { KumoRadarPanel } from "@/components/admin/KumoRadarPanel";

export default function AdminQueuesPage() {
  const { token, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:queues:read"
      titleEn="KumoMTA Queues, Shaping & Postmaster Radar"
      titleId="Antrean KumoMTA, Shaping & Radar Postmaster"
    >
      <KumoRadarPanel token={token} onStepUpRequired={openStepUpModal} />
    </AdminPageFrame>
  );
}
