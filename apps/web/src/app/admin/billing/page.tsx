"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { BillingOpsPanel } from "@/components/admin/BillingOpsPanel";

export default function AdminBillingPage() {
  const { token, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:billing:read"
      titleEn="Revenue, Dual-Currency Billing & e-Faktur"
      titleId="Pendapatan, Tagihan Multi-Mata Uang & e-Faktur"
    >
      <BillingOpsPanel token={token} onStepUpRequired={openStepUpModal} />
    </AdminPageFrame>
  );
}
