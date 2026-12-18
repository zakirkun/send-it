"use client";

import { useParams } from "next/navigation";
import { WebmailFolderView, WebmailWorkspace } from "@/components/mail/WebmailWorkspace";

const VALID_VIEWS: Record<string, WebmailFolderView> = {
  inbox: "inbox",
  starred: "starred",
  sent: "sent",
  drafts: "drafts",
  spam: "spam",
  archive: "archive",
  trash: "trash",
};

export default function MailFolderPage() {
  const params = useParams<{ folder: string }>();
  const folder = VALID_VIEWS[(params?.folder ?? "inbox").toLowerCase()] ?? "inbox";
  return <WebmailWorkspace folder={folder} />;
}
