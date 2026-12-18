"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { KycVettingPanel } from "@/components/admin/KycVettingPanel";

export default function AdminKycPage() {
  const { token, syncNavigation, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:kyc:read"
      titleEn="KYC & Fraud Vetting"
      titleId="Verifikasi KYC & Pencegahan Fraud"
    >
      <KycVettingPanel
        token={token}
        onNavRefresh={() => void syncNavigation()}
        onStepUpRequired={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
