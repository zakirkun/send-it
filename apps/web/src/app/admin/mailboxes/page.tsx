"use client";

import { useAdminAuth } from "@/components/admin/AdminAuthContext";
import { AdminPageFrame } from "@/components/admin/AdminPageFrame";
import { MailboxesAdminPanel } from "@/components/admin/MailboxesAdminPanel";

export default function AdminMailboxesPage() {
  const { token, hasPermission, openStepUpModal } = useAdminAuth();
  return (
    <AdminPageFrame
      requiredPermission="admin:mailboxes:read"
      titleEn="Hosted Mailboxes"
      titleId="Mailbox Hosting"
    >
      <MailboxesAdminPanel
        token={token}
        canManage={hasPermission("admin:mailboxes:manage")}
        onRequireStepUp={openStepUpModal}
      />
    </AdminPageFrame>
  );
}
