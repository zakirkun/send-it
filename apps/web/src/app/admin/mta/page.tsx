"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { MtaFleetPanel } from "@/components/admin/MtaFleetPanel";

export default function AdminMtaPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:mta:read"
      titleEn="MTA Fleet & IP Pools"
      titleId="Armada MTA & Pool IP"
    >
      <MtaFleetPanel
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
