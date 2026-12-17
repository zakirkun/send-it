package inbound

import (
	"strings"
	"testing"
)

func TestParseMultipartInboundMIMEWithAttachment(t *testing.T) {
	raw := "From: Customer <budi@gmail.com>\r\n" +
		"To: support@inbound.acme.co.id\r\n" +
		"Subject: Re: Invoice #8821\r\n" +
		"In-Reply-To: <orig-123@acme.co.id>\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=\"bnd42\"\r\n\r\n" +
		"--bnd42\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		"Attached is my payment proof.\r\n" +
		"--bnd42\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n\r\n" +
		"<p>Attached is my <b>payment proof</b>.</p>\r\n" +
		"--bnd42\r\n" +
		"Content-Type: application/pdf\r\n" +
		"Content-Disposition: attachment; filename=\"receipt.pdf\"\r\n\r\n" +
		"PDFDATA12345\r\n" +
		"--bnd42--\r\n"

	msg, err := ParseRawMIME("ws_1", raw)
	if err != nil {
		t.Fatalf("parse inbound mime: %v", err)
	}
	if msg.Subject != "Re: Invoice #8821" || !strings.Contains(msg.TextBody, "payment proof") || len(msg.Attachments) != 1 || msg.Attachments[0].Filename != "receipt.pdf" {
		t.Fatalf("unexpected parsed inbound message: %+v", msg)
	}
}
