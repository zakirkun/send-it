package mailbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMailboxLifecycleAliasCatchAllGuardRoutingAndMaildir(t *testing.T) {
	maildirRoot := t.TempDir()
	mgr := NewManager("mail.send-it.io", maildirRoot)

	// 1. Create dedicated catch-all mailbox + verify PBKDF2 app password
	mb, appPw, err := mgr.CreateMailbox("ws_test", "ops", "corp.co.id", "Corp Ops", 100, true)
	if err != nil {
		t.Fatalf("create mailbox: %v", err)
	}
	if !strings.HasPrefix(appPw, "mbpw_") {
		t.Fatalf("expected mbpw_ prefix, got %q", appPw)
	}
	if _, ok := mgr.VerifyAppPassword("ops@corp.co.id", appPw); !ok {
		t.Fatalf("expected app password verification to succeed")
	}
	if _, ok := mgr.VerifyAppPassword("ops@corp.co.id", "wrong-pass"); ok {
		t.Fatalf("expected invalid password to fail")
	}

	// 2. Create alias -> hello@corp.co.id -> ops@corp.co.id
	al, err := mgr.CreateAlias("ws_test", "hello@corp.co.id", mb.ID)
	if err != nil || al.TargetMailboxID != mb.ID {
		t.Fatalf("create alias failed: %v %+v", err, al)
	}

	// 3. Deliver clean inbound via alias -> lands in Inbox + writes Maildir++ file
	del1, err := mgr.DeliverInbound(DeliverInboundInput{
		WorkspaceID:  "ws_test",
		From:         "Client <client@gmail.com>",
		To:           []string{"hello@corp.co.id"},
		Subject:      "Project Proposal",
		MessageIDHdr: "<prop-1@gmail.com>",
		TextBody:     "Hello team, attached is our proposal.",
		GuardVerdict: "pass",
		SpamScore:    0.2,
		AIPhishScore: 0.01,
	})
	if err != nil || len(del1) != 1 || del1[0].Folder != FolderInbox {
		t.Fatalf("expected 1 inbox delivery via alias, got %v %+v", err, del1)
	}

	// Verify atomic Maildir++ file exists under root/corp.co.id/ops/new/
	newDir := filepath.Join(maildirRoot, "corp.co.id", "ops", "new")
	entries, err := os.ReadDir(newDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 Maildir++ .eml file in %s, got %d err=%v", newDir, len(entries), err)
	}

	// 4. Deliver reply via catch-all address (random@corp.co.id) -> threads with original message!
	del2, err := mgr.DeliverInbound(DeliverInboundInput{
		WorkspaceID:  "ws_test",
		From:         "Client <client@gmail.com>",
		To:           []string{"unmatched@corp.co.id"},
		Subject:      "Re: Project Proposal",
		InReplyTo:    "<prop-1@gmail.com>",
		TextBody:     "Following up on our earlier email.",
		GuardVerdict: "pass",
	})
	if err != nil || len(del2) != 1 || del2[0].ThreadID != del1[0].ThreadID {
		t.Fatalf("expected threaded catch-all delivery matching %s, got %+v", del1[0].ThreadID, del2)
	}

	// 5. Deliver phishing email -> Guard routes automatically into Spam folder!
	delSpam, err := mgr.DeliverInbound(DeliverInboundInput{
		WorkspaceID:  "ws_test",
		From:         "Scam <alert@fake-bank.xyz>",
		To:           []string{"ops@corp.co.id"},
		Subject:      "URGENT APK VERIFY",
		TextBody:     "Install malware.apk now",
		GuardVerdict: "block",
		SpamScore:    14.5,
		AIPhishScore: 0.96,
	})
	if err != nil || len(delSpam) != 1 || delSpam[0].Folder != FolderSpam {
		t.Fatalf("expected blocked phishing email in spam folder, got %+v", delSpam)
	}

	// 6. Export/Import persistence roundtrip preserves password hash and messages
	snap, err := mgr.ExportState()
	if err != nil {
		t.Fatalf("export state: %v", err)
	}
	mgr2 := NewManager("mail.send-it.io", "")
	if err := mgr2.ImportState(snap); err != nil {
		t.Fatalf("import state: %v", err)
	}
	if _, ok := mgr2.VerifyAppPassword("ops@corp.co.id", appPw); !ok {
		t.Fatalf("expected imported mailbox password hash to verify cleanly")
	}
	counts, err := mgr2.FolderCounts("ws_test", mb.ID)
	if err != nil || counts.Inbox != 2 || counts.Spam != 1 {
		t.Fatalf("expected 2 inbox + 1 spam after reload, got %+v err=%v", counts, err)
	}
}
