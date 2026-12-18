package mailbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func safeSegment(seg string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(seg))
	if clean == "" || strings.Contains(clean, "..") || strings.ContainsAny(clean, `/\:*?"<>|`) {
		return "", fmt.Errorf("unsafe maildir path segment %q", seg)
	}
	return clean, nil
}

// ensureMaildirStructure creates standard Native Linux Maildir++ directories (cur, new, tmp).
func ensureMaildirStructure(root, domain, localPart string) error {
	dom, err := safeSegment(domain)
	if err != nil {
		return err
	}
	lp, err := safeSegment(localPart)
	if err != nil {
		return err
	}
	base := filepath.Join(root, dom, lp)
	for _, sub := range []string{"cur", "new", "tmp"} {
		if mkErr := os.MkdirAll(filepath.Join(base, sub), 0o750); mkErr != nil {
			return mkErr
		}
	}
	return nil
}

// writeMaildirMessage performs crash-safe atomic Maildir++ delivery (tmp -> rename -> new).
func writeMaildirMessage(root, domain, localPart, rawMIME string) error {
	if err := ensureMaildirStructure(root, domain, localPart); err != nil {
		return err
	}
	dom, _ := safeSegment(domain)
	lp, _ := safeSegment(localPart)
	base := filepath.Join(root, dom, lp)

	fname := fmt.Sprintf("%d.%s.sendit,S=%d", time.Now().UTC().UnixNano(), randomHex(6), len(rawMIME))
	tmpPath := filepath.Join(base, "tmp", fname)
	newPath := filepath.Join(base, "new", fname)

	if err := os.WriteFile(tmpPath, []byte(rawMIME), 0o640); err != nil {
		return err
	}
	return os.Rename(tmpPath, newPath)
}

func buildRFC5322(msg Message) string {
	var b strings.Builder
	b.WriteString("From: " + msg.From + "\r\n")
	if len(msg.To) > 0 {
		b.WriteString("To: " + strings.Join(msg.To, ", ") + "\r\n")
	}
	if len(msg.CC) > 0 {
		b.WriteString("Cc: " + strings.Join(msg.CC, ", ") + "\r\n")
	}
	b.WriteString("Subject: " + msg.Subject + "\r\n")
	b.WriteString("Date: " + msg.ReceivedAt.Format(time.RFC1123Z) + "\r\n")
	if msg.MessageIDHdr != "" {
		b.WriteString("Message-ID: " + msg.MessageIDHdr + "\r\n")
	}
	if msg.InReplyTo != "" {
		b.WriteString("In-Reply-To: " + msg.InReplyTo + "\r\n")
	}
	b.WriteString("X-SendIt-Guard-Verdict: " + msg.GuardVerdict + "\r\n")
	if msg.HTMLBody != "" {
		b.WriteString("MIME-Version: 1.0\r\n")
		b.WriteString("Content-Type: text/html; charset=UTF-8\r\n\r\n")
		b.WriteString(msg.HTMLBody)
	} else {
		b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
		b.WriteString(msg.TextBody)
	}
	return b.String()
}
