package mailbox

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

// ErrHardFloorLocked is returned when a user tries to move a Hard-Safety-Floor blocked malware/phishing email into Inbox/Archive.
var ErrHardFloorLocked = errors.New("hard safety floor blocked malware/phishing message cannot be moved to inbox or archive; delete or empty spam instead")

const (
	mailboxPBKDF2Iterations = 100_000
	defaultQuotaMB          = 5120 // 5 GB default per hosted mailbox
)

// Folder names supported by the Hosted Mailbox & Webmail client.
const (
	FolderInbox   = "inbox"
	FolderSent    = "sent"
	FolderDrafts  = "drafts"
	FolderSpam    = "spam"
	FolderArchive = "archive"
	FolderTrash   = "trash"
)

var validFolders = map[string]bool{
	FolderInbox:   true,
	FolderSent:    true,
	FolderDrafts:  true,
	FolderSpam:    true,
	FolderArchive: true,
	FolderTrash:   true,
}

type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int    `json:"size_bytes"`
}

type Mailbox struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspace_id"`
	Address          string    `json:"address"`
	LocalPart        string    `json:"local_part"`
	Domain           string    `json:"domain"`
	DisplayName      string    `json:"display_name"`
	Status           string    `json:"status"` // active | suspended
	QuotaMB          int64     `json:"quota_mb"`
	UsedBytes        int64     `json:"used_bytes"`
	IsCatchAll       bool      `json:"is_catch_all"`
	AutoReplyEnabled bool      `json:"auto_reply_enabled"`
	AutoReplySubject string    `json:"auto_reply_subject,omitempty"`
	AutoReplyBody    string    `json:"auto_reply_body,omitempty"`
	SignatureHTML    string    `json:"signature_html,omitempty"`
	IMAPUsername     string    `json:"imap_username"`
	AppPasswordHash  string    `json:"-"`
	AppPasswordSalt  string    `json:"-"`
	MaildirPath      string    `json:"maildir_path"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Alias struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspace_id"`
	SourceAddress   string    `json:"source_address"`
	TargetMailboxID string    `json:"target_mailbox_id"`
	TargetAddress   string    `json:"target_address"`
	Enabled         bool      `json:"enabled"`
	CreatedAt       time.Time `json:"created_at"`
}

type Message struct {
	ID           string       `json:"id"`
	WorkspaceID  string       `json:"workspace_id"`
	MailboxID    string       `json:"mailbox_id"`
	ThreadID     string       `json:"thread_id"`
	MessageIDHdr string       `json:"message_id_header,omitempty"`
	InReplyTo    string       `json:"in_reply_to,omitempty"`
	Direction    string       `json:"direction"` // inbound | outbound
	Folder       string       `json:"folder"`    // inbox | sent | drafts | spam | archive | trash
	From         string       `json:"from"`
	To           []string     `json:"to"`
	CC           []string     `json:"cc,omitempty"`
	BCC          []string     `json:"bcc,omitempty"`
	Subject      string       `json:"subject"`
	Snippet      string       `json:"snippet"`
	TextBody     string       `json:"text_body"`
	HTMLBody     string       `json:"html_body,omitempty"`
	Attachments  []Attachment `json:"attachments,omitempty"`
	IsRead       bool         `json:"is_read"`
	IsStarred    bool         `json:"is_starred"`
	Labels       []string     `json:"labels,omitempty"`
	SizeBytes       int64        `json:"size_bytes"`
	GuardVerdict    string       `json:"guard_verdict"` // pass | quarantine | block
	HardFloorLocked bool         `json:"hard_floor_locked"`
	GuardSymbols    []string     `json:"guard_symbols,omitempty"`
	SpamScore       float64      `json:"spam_score"`
	AIPhishScore    float64      `json:"ai_phish_score"`
	ReceivedAt      time.Time    `json:"received_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

type FolderCounts struct {
	Inbox       int `json:"inbox"`
	UnreadInbox int `json:"unread_inbox"`
	Sent        int `json:"sent"`
	Drafts      int `json:"drafts"`
	Spam        int `json:"spam"`
	Archive     int `json:"archive"`
	Trash       int `json:"trash"`
	Starred     int `json:"starred"`
}

type ClientSettings struct {
	IMAPHost     string `json:"imap_host"`
	IMAPPort     int    `json:"imap_port"`
	IMAPSecurity string `json:"imap_security"`
	POP3Host     string `json:"pop3_host"`
	POP3Port     int    `json:"pop3_port"`
	SMTPHost     string `json:"smtp_host"`
	SMTPPort     int    `json:"smtp_port"`
	SMTPSPort    int    `json:"smtps_port"`
	Username     string `json:"username"`
	MaildirPath  string `json:"maildir_path"`
}

type ListMessagesFilter struct {
	Folder     string
	Query      string
	Starred    bool
	UnreadOnly bool
	Label      string
	Limit      int
}

type UpdateMessagePatch struct {
	IsRead    *bool
	IsStarred *bool
	Folder    *string
	Labels    []string
	SetLabels bool
}

type DeliverInboundInput struct {
	WorkspaceID     string
	From            string
	To              []string
	CC              []string
	Subject         string
	MessageIDHdr    string
	InReplyTo       string
	TextBody        string
	HTMLBody        string
	Attachments     []Attachment
	GuardVerdict    string
	HardFloorLocked bool
	GuardSymbols    []string
	SpamScore       float64
	AIPhishScore    float64
	RawMIME         string
}

type PlatformSummary struct {
	TotalMailboxes     int   `json:"total_mailboxes"`
	ActiveMailboxes    int   `json:"active_mailboxes"`
	SuspendedMailboxes int   `json:"suspended_mailboxes"`
	TotalAliases       int   `json:"total_aliases"`
	TotalMessages      int   `json:"total_messages"`
	SpamIntercepted    int   `json:"spam_intercepted"`
	TotalUsedBytes     int64 `json:"total_used_bytes"`
	MaildirEnabled     bool  `json:"maildir_enabled"`
	MaildirRoot        string `json:"maildir_root,omitempty"`
}

type Manager struct {
	mu           sync.RWMutex
	mailHostname string
	maildirRoot  string
	mailboxes    map[string]*Mailbox   // keyed by mailbox ID
	aliases      map[string]*Alias     // keyed by alias ID
	messages     map[string]*Message   // keyed by message ID
	backend      persistence.StateBackend
	saver        *persistence.DebouncedSaver
}

func NewManager(mailHostname, maildirRoot string) *Manager {
	host := strings.TrimSpace(mailHostname)
	if host == "" {
		host = "mail.send-it.io"
	}
	m := &Manager{
		mailHostname: host,
		maildirRoot:  strings.TrimSpace(maildirRoot),
		mailboxes:    make(map[string]*Mailbox),
		aliases:      make(map[string]*Alias),
		messages:     make(map[string]*Message),
	}
	if config.DevSeedsEnabled() {
		m.seedDevFixtures()
	}
	return m
}

func (m *Manager) seedDevFixtures() {
	now := time.Now().UTC()
	mb1 := &Mailbox{
		ID:            "mbx_support_001",
		WorkspaceID:   "ws_dev_default",
		Address:       "support@acme.co.id",
		LocalPart:     "support",
		Domain:        "acme.co.id",
		DisplayName:   "Acme Support Desk",
		Status:        "active",
		QuotaMB:       5120,
		IsCatchAll:    true,
		SignatureHTML: "<p>Best regards,<br/><strong>Acme Support Team</strong></p>",
		IMAPUsername:  "support@acme.co.id",
		MaildirPath:   "/var/mail/vhosts/acme.co.id/support",
		CreatedAt:     now.Add(-14 * 24 * time.Hour),
		UpdatedAt:     now.Add(-1 * time.Hour),
	}
	mb1.AppPasswordSalt = "dev-mbx-salt-001"
	mb1.AppPasswordHash = hashAppPassword("SendItMail#2026", mb1.AppPasswordSalt)

	mb2 := &Mailbox{
		ID:            "mbx_founder_001",
		WorkspaceID:   "ws_dev_default",
		Address:       "founder@acme.co.id",
		LocalPart:     "founder",
		Domain:        "acme.co.id",
		DisplayName:   "Budi Santoso",
		Status:        "active",
		QuotaMB:       10240,
		SignatureHTML: "<p>Budi Santoso · Acme Indonesia</p>",
		IMAPUsername:  "founder@acme.co.id",
		MaildirPath:   "/var/mail/vhosts/acme.co.id/founder",
		CreatedAt:     now.Add(-14 * 24 * time.Hour),
		UpdatedAt:     now.Add(-2 * time.Hour),
	}
	mb2.AppPasswordSalt = "dev-mbx-salt-002"
	mb2.AppPasswordHash = hashAppPassword("SendItMail#2026", mb2.AppPasswordSalt)

	m.mailboxes[mb1.ID] = mb1
	m.mailboxes[mb2.ID] = mb2

	alias1 := &Alias{
		ID:              "als_help_001",
		WorkspaceID:     "ws_dev_default",
		SourceAddress:   "help@acme.co.id",
		TargetMailboxID: mb1.ID,
		TargetAddress:   mb1.Address,
		Enabled:         true,
		CreatedAt:       now.Add(-10 * 24 * time.Hour),
	}
	m.aliases[alias1.ID] = alias1

	seedMsgs := []Message{
		{
			ID:           "mbm_seed_001",
			WorkspaceID:  "ws_dev_default",
			MailboxID:    mb1.ID,
			ThreadID:     "thr_invoice_881",
			MessageIDHdr: "<inv-881@partner.id>",
			Direction:    "inbound",
			Folder:       FolderInbox,
			From:         "Siti Finance <finance@nusantara-retail.co.id>",
			To:           []string{"support@acme.co.id"},
			Subject:      "Request Coretax e-Faktur NPWP update for Invoice #INV-2026-881",
			TextBody:     "Halo tim Acme,\n\nMohon bantuannya untuk memperbarui NPWP 16-digit kami pada faktur pajak bulan ini dan mengirimkan kembali CSV e-Faktur Coretax.\n\nTerima kasih,\nSiti",
			HTMLBody:     "<p>Halo tim Acme,</p><p>Mohon bantuannya untuk memperbarui <strong>NPWP 16-digit</strong> kami pada faktur pajak bulan ini dan mengirimkan kembali CSV e-Faktur Coretax.</p><p>Terima kasih,<br/>Siti</p>",
			IsRead:       false,
			IsStarred:    true,
			Labels:       []string{"billing", "pkp"},
			GuardVerdict: "pass",
			SpamScore:    0.3,
			AIPhishScore: 0.02,
			ReceivedAt:   now.Add(-42 * time.Minute),
			UpdatedAt:    now.Add(-42 * time.Minute),
		},
		{
			ID:           "mbm_seed_002",
			WorkspaceID:  "ws_dev_default",
			MailboxID:    mb1.ID,
			ThreadID:     "thr_dkim_rollout",
			MessageIDHdr: "<ops-dkim-1@acme.co.id>",
			Direction:    "inbound",
			Folder:       FolderInbox,
			From:         "Rian Engineer <rian@acme.co.id>",
			To:           []string{"support@acme.co.id"},
			Subject:      "2048-bit DKIM rotation completed on acme.co.id",
			TextBody:     "Hi team,\n\nWe just finished rotating the 2048-bit RSA DKIM key on acme.co.id and confirmed DMARC p=quarantine alignment via Send-It Domains.\n\nInbox placement on Gmail and Yahoo looks clean.",
			HTMLBody:     "<p>Hi team,</p><p>We just finished rotating the <strong>2048-bit RSA DKIM</strong> key on <code>acme.co.id</code> and confirmed DMARC <code>p=quarantine</code> alignment via Send-It Domains.</p><p>Inbox placement on Gmail and Yahoo looks clean.</p>",
			IsRead:       true,
			IsStarred:    false,
			Labels:       []string{"deliverability"},
			GuardVerdict: "pass",
			SpamScore:    0.1,
			AIPhishScore: 0.01,
			ReceivedAt:   now.Add(-3 * time.Hour),
			UpdatedAt:    now.Add(-2 * time.Hour),
		},
		{
			ID:           "mbm_seed_003",
			WorkspaceID:  "ws_dev_default",
			MailboxID:    mb1.ID,
			ThreadID:     "thr_phish_001",
			MessageIDHdr: "<alert-99@bca-tarif-verifikasi.xyz>",
			Direction:    "inbound",
			Folder:       FolderSpam,
			From:         "CS Bank <alert@bca-tarif-verifikasi.xyz>",
			To:           []string{"support@acme.co.id"},
			Subject:      "URGENT!!! Verifikasi Perubahan Tarif Transfer Rp 150.000",
			TextBody:     "Rekening perusahaan Anda akan dikenakan tarif baru. Buka lampiran cek_formulir_tarif.apk segera untuk pembatalan.",
			Attachments:  []Attachment{{Filename: "cek_formulir_tarif.apk", ContentType: "application/vnd.android.package-archive", SizeBytes: 421888}},
			IsRead:          false,
			IsStarred:       false,
			Labels:          []string{"guard:hard-floor"},
			GuardVerdict:    "block",
			HardFloorLocked: true,
			GuardSymbols:    []string{"HARD_FLOOR_EXECUTABLE_ATTACHMENT", "HARD_FLOOR_ID_BANK_PHISHING"},
			SpamScore:       15.4,
			AIPhishScore:    0.97,
			ReceivedAt:   now.Add(-5 * time.Hour),
			UpdatedAt:    now.Add(-5 * time.Hour),
		},
		{
			ID:           "mbm_seed_004",
			WorkspaceID:  "ws_dev_default",
			MailboxID:    mb1.ID,
			ThreadID:     "thr_welcome_sent",
			MessageIDHdr: "<sent-001@acme.co.id>",
			Direction:    "outbound",
			Folder:       FolderSent,
			From:         "Acme Support Desk <support@acme.co.id>",
			To:           []string{"partner@cloud-id.com"},
			Subject:      "Welcome to Acme — Your Dedicated SMTP Credentials",
			TextBody:     "Hello,\n\nYour workspace is verified on Trust Tier T2. You can connect via STARTTLS port 587 or REST API /v1/emails.",
			IsRead:       true,
			IsStarred:    false,
			Labels:       []string{"onboarding"},
			GuardVerdict: "pass",
			SpamScore:    0.2,
			AIPhishScore: 0.01,
			ReceivedAt:   now.Add(-7 * time.Hour),
			UpdatedAt:    now.Add(-7 * time.Hour),
		},
		{
			ID:           "mbm_seed_005",
			WorkspaceID:  "ws_dev_default",
			MailboxID:    mb2.ID,
			ThreadID:     "thr_q4_review",
			MessageIDHdr: "<board-q4@acme.co.id>",
			Direction:    "inbound",
			Folder:       FolderInbox,
			From:         "Dewi Ops <dewi@acme.co.id>",
			To:           []string{"founder@acme.co.id"},
			Subject:      "Weekly KumoMTA IP Warmup & Deliverability Digest",
			TextBody:     "Hi Budi,\n\nDedicated IP warmup reached Day 18 with 99.4% delivery rate and 0.04% complaint rate across Gmail & Yahoo.",
			IsRead:       false,
			IsStarred:    true,
			Labels:       []string{"executive"},
			GuardVerdict: "pass",
			SpamScore:    0.2,
			AIPhishScore: 0.01,
			ReceivedAt:   now.Add(-90 * time.Minute),
			UpdatedAt:    now.Add(-90 * time.Minute),
		},
	}

	for i := range seedMsgs {
		msg := seedMsgs[i]
		msg.Snippet = makeSnippet(msg.TextBody, msg.HTMLBody)
		msg.SizeBytes = estimateMessageBytes(msg)
		m.messages[msg.ID] = &msg
		if mb, ok := m.mailboxes[msg.MailboxID]; ok {
			mb.UsedBytes += msg.SizeBytes
		}
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashAppPassword(password, salt string) string {
	dk, err := pbkdf2.Key(sha256.New, password, []byte(salt), mailboxPBKDF2Iterations, 32)
	if err != nil {
		return ""
	}
	return base64.RawStdEncoding.EncodeToString(dk)
}

func normalizeAddress(raw string) (localPart, domain, full string, err error) {
	s := strings.TrimSpace(raw)
	if parsed, parseErr := mail.ParseAddress(s); parseErr == nil && parsed != nil {
		s = parsed.Address
	}
	s = strings.ToLower(strings.TrimSpace(s))
	parts := strings.Split(s, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || !strings.Contains(parts[1], ".") {
		return "", "", "", errors.New("valid email address (local@domain.tld) is required")
	}
	if strings.ContainsAny(parts[0], " /\\<>\"';\r\n") || strings.ContainsAny(parts[1], " /\\<>\"';\r\n") {
		return "", "", "", errors.New("email address contains invalid characters")
	}
	return parts[0], parts[1], parts[0] + "@" + parts[1], nil
}

func normalizeSubjectForThread(subject string) string {
	s := strings.TrimSpace(strings.ToLower(subject))
	for {
		switch {
		case strings.HasPrefix(s, "re:"):
			s = strings.TrimSpace(strings.TrimPrefix(s, "re:"))
		case strings.HasPrefix(s, "fwd:"):
			s = strings.TrimSpace(strings.TrimPrefix(s, "fwd:"))
		case strings.HasPrefix(s, "fw:"):
			s = strings.TrimSpace(strings.TrimPrefix(s, "fw:"))
		default:
			return s
		}
	}
}

func makeSnippet(textBody, htmlBody string) string {
	raw := strings.TrimSpace(textBody)
	if raw == "" {
		raw = stripHTMLTags(htmlBody)
	}
	raw = strings.Join(strings.Fields(raw), " ")
	if len(raw) > 160 {
		return raw[:157] + "..."
	}
	return raw
}

func stripHTMLTags(in string) string {
	var b strings.Builder
	inTag := false
	for _, r := range in {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			b.WriteByte(' ')
			continue
		}
		if !inTag {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func estimateMessageBytes(msg Message) int64 {
	size := int64(len(msg.Subject) + len(msg.TextBody) + len(msg.HTMLBody) + 512)
	for _, a := range msg.Attachments {
		size += int64(a.SizeBytes)
	}
	if size < 256 {
		size = 256
	}
	return size
}

func cloneMailbox(in *Mailbox) Mailbox {
	if in == nil {
		return Mailbox{}
	}
	return *in
}

func cloneMessage(in *Message) Message {
	if in == nil {
		return Message{}
	}
	cp := *in
	if in.To != nil {
		cp.To = append([]string(nil), in.To...)
	}
	if in.CC != nil {
		cp.CC = append([]string(nil), in.CC...)
	}
	if in.BCC != nil {
		cp.BCC = append([]string(nil), in.BCC...)
	}
	if in.Labels != nil {
		cp.Labels = append([]string(nil), in.Labels...)
	}
	if in.Attachments != nil {
		cp.Attachments = append([]Attachment(nil), in.Attachments...)
	}
	if in.GuardSymbols != nil {
		cp.GuardSymbols = append([]string(nil), in.GuardSymbols...)
	}
	return cp
}

// --- Mailbox Provisioning & Aliases ---

func (m *Manager) CreateMailbox(workspaceID, localPart, domain, displayName string, quotaMB int64, isCatchAll bool) (Mailbox, string, error) {
	addrInput := strings.TrimSpace(localPart)
	if !strings.Contains(addrInput, "@") {
		addrInput = strings.TrimSpace(localPart) + "@" + strings.TrimSpace(domain)
	}
	lp, dom, full, err := normalizeAddress(addrInput)
	if err != nil {
		return Mailbox{}, "", err
	}
	if quotaMB <= 0 {
		quotaMB = defaultQuotaMB
	}
	if quotaMB > 102400 {
		quotaMB = 102400 // 100 GB cap
	}
	disp := strings.TrimSpace(displayName)
	if disp == "" {
		disp = lp
	}

	plainPassword := "mbpw_" + randomHex(12)
	salt := randomHex(12)
	pwHash := hashAppPassword(plainPassword, salt)

	now := time.Now().UTC()

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.mailboxes {
		if existing.Address == full {
			return Mailbox{}, "", fmt.Errorf("mailbox %s already exists", full)
		}
		if isCatchAll && existing.WorkspaceID == workspaceID && existing.Domain == dom && existing.IsCatchAll {
			existing.IsCatchAll = false
			existing.UpdatedAt = now
		}
	}

	baseMaildir := m.maildirRoot
	if baseMaildir == "" {
		baseMaildir = "/var/mail/vhosts"
	}

	mb := &Mailbox{
		ID:              "mbx_" + randomHex(6),
		WorkspaceID:     workspaceID,
		Address:         full,
		LocalPart:       lp,
		Domain:          dom,
		DisplayName:     disp,
		Status:          "active",
		QuotaMB:         quotaMB,
		UsedBytes:       0,
		IsCatchAll:      isCatchAll,
		IMAPUsername:    full,
		AppPasswordHash: pwHash,
		AppPasswordSalt: salt,
		MaildirPath:     strings.TrimRight(baseMaildir, "/") + "/" + dom + "/" + lp,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	m.mailboxes[mb.ID] = mb
	m.markDirtyLocked()

	if m.maildirRoot != "" {
		_ = ensureMaildirStructure(m.maildirRoot, dom, lp)
	}
	return cloneMailbox(mb), plainPassword, nil
}

func (m *Manager) ListMailboxes(workspaceID string) []Mailbox {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Mailbox, 0)
	for _, mb := range m.mailboxes {
		if mb.WorkspaceID == workspaceID {
			out = append(out, cloneMailbox(mb))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Address < out[j].Address
	})
	return out
}

func (m *Manager) GetMailbox(workspaceID, mailboxID string) (Mailbox, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return Mailbox{}, false
	}
	return cloneMailbox(mb), true
}

func (m *Manager) UpdateMailbox(
	workspaceID, mailboxID string,
	displayName *string,
	quotaMB *int64,
	isCatchAll *bool,
	autoReplyEnabled *bool,
	autoReplySubject *string,
	autoReplyBody *string,
	signatureHTML *string,
	status *string,
) (Mailbox, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return Mailbox{}, errors.New("mailbox not found")
	}
	now := time.Now().UTC()
	if displayName != nil {
		if d := strings.TrimSpace(*displayName); d != "" {
			mb.DisplayName = d
		}
	}
	if quotaMB != nil && *quotaMB > 0 {
		q := *quotaMB
		if q > 102400 {
			q = 102400
		}
		mb.QuotaMB = q
	}
	if isCatchAll != nil {
		if *isCatchAll {
			for _, other := range m.mailboxes {
				if other.ID != mb.ID && other.WorkspaceID == mb.WorkspaceID && other.Domain == mb.Domain && other.IsCatchAll {
					other.IsCatchAll = false
					other.UpdatedAt = now
				}
			}
		}
		mb.IsCatchAll = *isCatchAll
	}
	if autoReplyEnabled != nil {
		mb.AutoReplyEnabled = *autoReplyEnabled
	}
	if autoReplySubject != nil {
		mb.AutoReplySubject = strings.TrimSpace(*autoReplySubject)
	}
	if autoReplyBody != nil {
		mb.AutoReplyBody = strings.TrimSpace(*autoReplyBody)
	}
	if signatureHTML != nil {
		mb.SignatureHTML = strings.TrimSpace(*signatureHTML)
	}
	if status != nil {
		st := strings.ToLower(strings.TrimSpace(*status))
		if st != "active" && st != "suspended" {
			return Mailbox{}, errors.New("status must be 'active' or 'suspended'")
		}
		mb.Status = st
	}
	mb.UpdatedAt = now
	m.markDirtyLocked()
	return cloneMailbox(mb), nil
}

func (m *Manager) DeleteMailbox(workspaceID, mailboxID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return false
	}
	delete(m.mailboxes, mailboxID)
	for aid, al := range m.aliases {
		if al.TargetMailboxID == mailboxID {
			delete(m.aliases, aid)
		}
	}
	for mid, msg := range m.messages {
		if msg.MailboxID == mailboxID {
			delete(m.messages, mid)
		}
	}
	m.markDirtyLocked()
	return true
}

func (m *Manager) RotateAppPassword(workspaceID, mailboxID string) (Mailbox, string, error) {
	plainPassword := "mbpw_" + randomHex(12)
	salt := randomHex(12)
	pwHash := hashAppPassword(plainPassword, salt)

	m.mu.Lock()
	defer m.mu.Unlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return Mailbox{}, "", errors.New("mailbox not found")
	}
	mb.AppPasswordSalt = salt
	mb.AppPasswordHash = pwHash
	mb.UpdatedAt = time.Now().UTC()
	m.markDirtyLocked()
	return cloneMailbox(mb), plainPassword, nil
}

// VerifyAppPassword authenticates an IMAP/POP3/SMTP mailbox login using constant-time PBKDF2 verification.
func (m *Manager) VerifyAppPassword(address, password string) (Mailbox, bool) {
	_, _, norm, err := normalizeAddress(address)
	if err != nil {
		return Mailbox{}, false
	}
	m.mu.RLock()
	var target Mailbox
	found := false
	for _, mb := range m.mailboxes {
		if mb.Address == norm && mb.Status == "active" {
			target = cloneMailbox(mb)
			found = true
			break
		}
	}
	m.mu.RUnlock()
	if !found {
		_ = hashAppPassword(password, "dummy-mbx-salt")
		return Mailbox{}, false
	}
	computed := hashAppPassword(password, target.AppPasswordSalt)
	if subtle.ConstantTimeCompare([]byte(computed), []byte(target.AppPasswordHash)) != 1 {
		return Mailbox{}, false
	}
	return target, true
}

func (m *Manager) CreateAlias(workspaceID, sourceAddress, targetMailboxID string) (Alias, error) {
	_, _, src, err := normalizeAddress(sourceAddress)
	if err != nil {
		return Alias{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	target, ok := m.mailboxes[targetMailboxID]
	if !ok || target.WorkspaceID != workspaceID {
		return Alias{}, errors.New("target mailbox not found in workspace")
	}
	for _, existing := range m.aliases {
		if existing.SourceAddress == src {
			return Alias{}, fmt.Errorf("alias %s already exists", src)
		}
	}
	for _, mb := range m.mailboxes {
		if mb.Address == src {
			return Alias{}, fmt.Errorf("address %s is already a dedicated mailbox", src)
		}
	}
	al := &Alias{
		ID:              "als_" + randomHex(6),
		WorkspaceID:     workspaceID,
		SourceAddress:   src,
		TargetMailboxID: target.ID,
		TargetAddress:   target.Address,
		Enabled:         true,
		CreatedAt:       time.Now().UTC(),
	}
	m.aliases[al.ID] = al
	m.markDirtyLocked()
	return *al, nil
}

func (m *Manager) ListAliases(workspaceID string) []Alias {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Alias, 0)
	for _, al := range m.aliases {
		if al.WorkspaceID == workspaceID {
			out = append(out, *al)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].SourceAddress < out[j].SourceAddress
	})
	return out
}

func (m *Manager) DeleteAlias(workspaceID, aliasID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	al, ok := m.aliases[aliasID]
	if !ok || al.WorkspaceID != workspaceID {
		return false
	}
	delete(m.aliases, aliasID)
	m.markDirtyLocked()
	return true
}

func (m *Manager) ClientSettingsFor(mb Mailbox) ClientSettings {
	host := m.mailHostname
	return ClientSettings{
		IMAPHost:     "imap." + strings.TrimPrefix(host, "mail."),
		IMAPPort:     993,
		IMAPSecurity: "SSL/TLS",
		POP3Host:     "pop3." + strings.TrimPrefix(host, "mail."),
		POP3Port:     995,
		SMTPHost:     "smtp." + strings.TrimPrefix(host, "mail."),
		SMTPPort:     587,
		SMTPSPort:    465,
		Username:     mb.IMAPUsername,
		MaildirPath:  mb.MaildirPath,
	}
}

// ExportLinuxConfig returns Native Linux Dovecot virtual userdb + Postfix virtual maps snippets.
func (m *Manager) ExportLinuxConfig(workspaceID string) map[string]any {
	mailboxes := m.ListMailboxes(workspaceID)
	aliases := m.ListAliases(workspaceID)

	var dovecotLines []string
	var postfixMailboxes []string
	var postfixAliases []string

	for _, mb := range mailboxes {
		if mb.Status != "active" {
			continue
		}
		dovecotLines = append(dovecotLines,
			fmt.Sprintf("%s:{PBKDF2-SHA256}%s:5000:5000::%s::userdb_quota_rule=*:storage=%dM",
				mb.Address, mb.AppPasswordHash, mb.MaildirPath, mb.QuotaMB))
		postfixMailboxes = append(postfixMailboxes,
			fmt.Sprintf("%s    %s/%s/", mb.Address, mb.Domain, mb.LocalPart))
		if mb.IsCatchAll {
			postfixAliases = append(postfixAliases,
				fmt.Sprintf("@%s    %s", mb.Domain, mb.Address))
		}
	}
	for _, al := range aliases {
		if al.Enabled {
			postfixAliases = append(postfixAliases,
				fmt.Sprintf("%s    %s", al.SourceAddress, al.TargetAddress))
		}
	}

	return map[string]any{
		"maildir_enabled":      m.maildirRoot != "",
		"maildir_root":         m.maildirRoot,
		"imap_endpoint":        "imap." + strings.TrimPrefix(m.mailHostname, "mail.") + ":993 (SSL/TLS)",
		"smtp_endpoint":        "smtp." + strings.TrimPrefix(m.mailHostname, "mail.") + ":587 (STARTTLS)",
		"dovecot_users_file":   strings.Join(dovecotLines, "\n"),
		"postfix_vmailbox_map": strings.Join(postfixMailboxes, "\n"),
		"postfix_valias_map":   strings.Join(postfixAliases, "\n"),
	}
}

// --- Inbound Delivery, Threading & Outbound Mail Operations ---

func (m *Manager) resolveRecipientLocked(workspaceID, addr string) *Mailbox {
	_, dom, norm, err := normalizeAddress(addr)
	if err != nil {
		return nil
	}
	// 1. Exact mailbox match
	for _, mb := range m.mailboxes {
		if mb.Address == norm && mb.Status == "active" && (workspaceID == "" || mb.WorkspaceID == workspaceID) {
			return mb
		}
	}
	// 2. Alias match
	for _, al := range m.aliases {
		if al.Enabled && al.SourceAddress == norm && (workspaceID == "" || al.WorkspaceID == workspaceID) {
			if mb, ok := m.mailboxes[al.TargetMailboxID]; ok && mb.Status == "active" {
				return mb
			}
		}
	}
	// 3. Domain catch-all match
	for _, mb := range m.mailboxes {
		if mb.IsCatchAll && mb.Domain == dom && mb.Status == "active" && (workspaceID == "" || mb.WorkspaceID == workspaceID) {
			return mb
		}
	}
	return nil
}

func (m *Manager) resolveThreadIDLocked(mailboxID, inReplyTo, subject string) string {
	cleanInReply := strings.TrimSpace(inReplyTo)
	if cleanInReply != "" {
		for _, existing := range m.messages {
			if existing.MailboxID == mailboxID && existing.MessageIDHdr == cleanInReply {
				return existing.ThreadID
			}
		}
	}
	normSubj := normalizeSubjectForThread(subject)
	if normSubj != "" {
		for _, existing := range m.messages {
			if existing.MailboxID == mailboxID && normalizeSubjectForThread(existing.Subject) == normSubj {
				return existing.ThreadID
			}
		}
	}
	return "thr_" + randomHex(6)
}

// DeliverInbound delivers an inbound Guard-evaluated email to every matching recipient mailbox (exact, alias, or catch-all).
// Defense-in-depth: ALWAYS enforces Send-It's Hard Safety Floor in-process and fails safe to Spam when GuardVerdict is omitted.
func (m *Manager) DeliverInbound(in DeliverInboundInput) ([]Message, error) {
	if len(in.To) == 0 && len(in.CC) == 0 {
		return nil, errors.New("at least one recipient is required")
	}
	now := time.Now().UTC()

	// Defense-in-depth: re-evaluate deterministic Hard Safety Floor directly on inbound payload.
	attMeta := make([]guard.AttachmentMeta, 0, len(in.Attachments))
	for _, a := range in.Attachments {
		attMeta = append(attMeta, guard.AttachmentMeta{
			Filename: a.Filename, ContentType: a.ContentType, SizeBytes: a.SizeBytes,
		})
	}
	floorReq := guard.EvaluateRequest{
		WorkspaceID: in.WorkspaceID,
		StreamType:  "transactional",
		From:        in.From,
		To:          in.To,
		Subject:     in.Subject,
		HTML:        in.HTMLBody,
		Text:        in.TextBody,
		Attachments: attMeta,
		DryRun:      true,
	}
	verdict := strings.ToLower(strings.TrimSpace(in.GuardVerdict))
	unverified := verdict == ""
	if unverified {
		// Fail-closed: never treat an unevaluated inbound message as "pass".
		verdict = "quarantine"
	}
	merged := guard.EnforceSafetyFloor(floorReq, guard.GuardVerdict{
		Verdict:      verdict,
		SpamScore:    in.SpamScore,
		AIPhishScore: in.AIPhishScore,
	})
	verdict = merged.Verdict
	hardFloorLocked := in.HardFloorLocked || guard.IsHardFloorBlock(merged)
	if merged.SpamScore > in.SpamScore {
		in.SpamScore = merged.SpamScore
	}
	if merged.AIPhishScore > in.AIPhishScore {
		in.AIPhishScore = merged.AIPhishScore
	}

	symbols := append([]string(nil), in.GuardSymbols...)
	seenSyms := make(map[string]bool, len(symbols))
	for _, s := range symbols {
		seenSyms[s] = true
	}
	for _, s := range merged.TriggeredSymbols {
		if !seenSyms[s.Name] {
			seenSyms[s.Name] = true
			symbols = append(symbols, s.Name)
		}
	}

	targetFolder := FolderInbox
	var labels []string
	if unverified {
		labels = append(labels, "guard:unverified_quarantine")
	}
	if hardFloorLocked || verdict == "block" || verdict == "quarantine" || in.SpamScore >= 5.0 || in.AIPhishScore >= 0.70 {
		targetFolder = FolderSpam
		if hardFloorLocked {
			labels = append(labels, "guard:hard-floor")
		} else {
			labels = append(labels, "guard:"+verdict)
		}
	}

	safeHTML := in.HTMLBody
	if hardFloorLocked || targetFolder == FolderSpam {
		safeHTML = guard.SanitizeDangerousHTML(in.HTMLBody)
	}

	rcpts := make([]string, 0, len(in.To)+len(in.CC))
	rcpts = append(rcpts, in.To...)
	rcpts = append(rcpts, in.CC...)

	m.mu.Lock()
	delivered := make([]Message, 0)
	seenMailboxes := make(map[string]bool)
	var maildirTasks []struct {
		domain, localPart, rawMIME string
	}

	for _, rAddr := range rcpts {
		mb := m.resolveRecipientLocked(in.WorkspaceID, rAddr)
		if mb == nil || seenMailboxes[mb.ID] {
			continue
		}
		seenMailboxes[mb.ID] = true

		msgIDHdr := strings.TrimSpace(in.MessageIDHdr)
		if msgIDHdr == "" {
			msgIDHdr = fmt.Sprintf("<%s@%s>", randomHex(8), m.mailHostname)
		}
		threadID := m.resolveThreadIDLocked(mb.ID, in.InReplyTo, in.Subject)

		msg := Message{
			ID:              "mbm_" + randomHex(6),
			WorkspaceID:     mb.WorkspaceID,
			MailboxID:       mb.ID,
			ThreadID:        threadID,
			MessageIDHdr:    msgIDHdr,
			InReplyTo:       strings.TrimSpace(in.InReplyTo),
			Direction:       "inbound",
			Folder:          targetFolder,
			From:            strings.TrimSpace(in.From),
			To:              append([]string(nil), in.To...),
			CC:              append([]string(nil), in.CC...),
			Subject:         strings.TrimSpace(in.Subject),
			TextBody:        in.TextBody,
			HTMLBody:        safeHTML,
			Attachments:     append([]Attachment(nil), in.Attachments...),
			IsRead:          false,
			IsStarred:       false,
			Labels:          append([]string(nil), labels...),
			GuardVerdict:    verdict,
			HardFloorLocked: hardFloorLocked,
			GuardSymbols:    append([]string(nil), symbols...),
			SpamScore:       in.SpamScore,
			AIPhishScore:    in.AIPhishScore,
			ReceivedAt:      now,
			UpdatedAt:       now,
		}
		msg.Snippet = makeSnippet(msg.TextBody, msg.HTMLBody)
		msg.SizeBytes = estimateMessageBytes(msg)

		quotaBytes := mb.QuotaMB * 1024 * 1024
		if quotaBytes > 0 && mb.UsedBytes+msg.SizeBytes > quotaBytes {
			continue
		}
		m.messages[msg.ID] = &msg
		mb.UsedBytes += msg.SizeBytes
		mb.UpdatedAt = now
		delivered = append(delivered, cloneMessage(&msg))

		if m.maildirRoot != "" {
			raw := in.RawMIME
			if strings.TrimSpace(raw) == "" {
				raw = buildRFC5322(msg)
			}
			maildirTasks = append(maildirTasks, struct{ domain, localPart, rawMIME string }{
				domain: mb.Domain, localPart: mb.LocalPart, rawMIME: raw,
			})
		}
	}
	if len(delivered) > 0 {
		m.markDirtyLocked()
	}
	m.mu.Unlock()

	for _, t := range maildirTasks {
		_ = writeMaildirMessage(m.maildirRoot, t.domain, t.localPart, t.rawMIME)
	}
	return delivered, nil
}

// RecordSent stores an outbound sent message inside the sender mailbox's Sent folder.
func (m *Manager) RecordSent(
	workspaceID, mailboxID string,
	to, cc, bcc []string,
	subject, textBody, htmlBody, inReplyTo, threadID, messageIDHdr, guardVerdict string,
	spamScore, aiPhishScore float64,
	draftID string,
) (Message, error) {
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || mb.WorkspaceID != workspaceID {
		return Message{}, errors.New("mailbox not found")
	}
	if mb.Status != "active" {
		return Message{}, errors.New("mailbox is suspended")
	}
	if draftID != "" {
		if old, exists := m.messages[draftID]; exists && old.MailboxID == mailboxID && old.Folder == FolderDrafts {
			mb.UsedBytes = maxInt64(0, mb.UsedBytes-old.SizeBytes)
			delete(m.messages, draftID)
		}
	}
	resolvedThread := strings.TrimSpace(threadID)
	if resolvedThread == "" {
		resolvedThread = m.resolveThreadIDLocked(mailboxID, inReplyTo, subject)
	}
	hdr := strings.TrimSpace(messageIDHdr)
	if hdr == "" {
		hdr = fmt.Sprintf("<%s@%s>", randomHex(8), mb.Domain)
	}
	fromFormatted := fmt.Sprintf("%s <%s>", mb.DisplayName, mb.Address)
	msg := Message{
		ID:           "mbm_" + randomHex(6),
		WorkspaceID:  workspaceID,
		MailboxID:    mailboxID,
		ThreadID:     resolvedThread,
		MessageIDHdr: hdr,
		InReplyTo:    strings.TrimSpace(inReplyTo),
		Direction:    "outbound",
		Folder:       FolderSent,
		From:         fromFormatted,
		To:           append([]string(nil), to...),
		CC:           append([]string(nil), cc...),
		BCC:          append([]string(nil), bcc...),
		Subject:      strings.TrimSpace(subject),
		TextBody:     textBody,
		HTMLBody:     htmlBody,
		IsRead:       true,
		IsStarred:    false,
		GuardVerdict: guardVerdict,
		SpamScore:    spamScore,
		AIPhishScore: aiPhishScore,
		ReceivedAt:   now,
		UpdatedAt:    now,
	}
	msg.Snippet = makeSnippet(msg.TextBody, msg.HTMLBody)
	msg.SizeBytes = estimateMessageBytes(msg)
	m.messages[msg.ID] = &msg
	mb.UsedBytes += msg.SizeBytes
	mb.UpdatedAt = now
	m.markDirtyLocked()
	return cloneMessage(&msg), nil
}

// SaveDraft creates or updates a draft message inside the mailbox's Drafts folder.
func (m *Manager) SaveDraft(
	workspaceID, mailboxID, draftID string,
	to, cc []string,
	subject, textBody, htmlBody, inReplyTo, threadID string,
) (Message, error) {
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || mb.WorkspaceID != workspaceID {
		return Message{}, errors.New("mailbox not found")
	}
	if mb.Status != "active" {
		return Message{}, errors.New("mailbox is suspended")
	}
	if draftID != "" {
		if existing, exists := m.messages[draftID]; exists && existing.MailboxID == mailboxID && existing.Folder == FolderDrafts {
			mb.UsedBytes = maxInt64(0, mb.UsedBytes-existing.SizeBytes)
			existing.To = append([]string(nil), to...)
			existing.CC = append([]string(nil), cc...)
			existing.Subject = strings.TrimSpace(subject)
			existing.TextBody = textBody
			existing.HTMLBody = htmlBody
			existing.InReplyTo = strings.TrimSpace(inReplyTo)
			if strings.TrimSpace(threadID) != "" {
				existing.ThreadID = strings.TrimSpace(threadID)
			}
			existing.Snippet = makeSnippet(textBody, htmlBody)
			existing.SizeBytes = estimateMessageBytes(*existing)
			existing.UpdatedAt = now
			mb.UsedBytes += existing.SizeBytes
			m.markDirtyLocked()
			return cloneMessage(existing), nil
		}
	}
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		tid = m.resolveThreadIDLocked(mailboxID, inReplyTo, subject)
	}
	msg := Message{
		ID:           "mbm_" + randomHex(6),
		WorkspaceID:  workspaceID,
		MailboxID:    mailboxID,
		ThreadID:     tid,
		InReplyTo:    strings.TrimSpace(inReplyTo),
		Direction:    "outbound",
		Folder:       FolderDrafts,
		From:         fmt.Sprintf("%s <%s>", mb.DisplayName, mb.Address),
		To:           append([]string(nil), to...),
		CC:           append([]string(nil), cc...),
		Subject:      strings.TrimSpace(subject),
		TextBody:     textBody,
		HTMLBody:     htmlBody,
		IsRead:       true,
		GuardVerdict: "pass",
		ReceivedAt:   now,
		UpdatedAt:    now,
	}
	msg.Snippet = makeSnippet(textBody, htmlBody)
	msg.SizeBytes = estimateMessageBytes(msg)
	m.messages[msg.ID] = &msg
	mb.UsedBytes += msg.SizeBytes
	m.markDirtyLocked()
	return cloneMessage(&msg), nil
}

func (m *Manager) FolderCounts(workspaceID, mailboxID string) (FolderCounts, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return FolderCounts{}, errors.New("mailbox not found")
	}
	var c FolderCounts
	for _, msg := range m.messages {
		if msg.MailboxID != mailboxID {
			continue
		}
		if msg.IsStarred && msg.Folder != FolderTrash && msg.Folder != FolderSpam {
			c.Starred++
		}
		switch msg.Folder {
		case FolderInbox:
			c.Inbox++
			if !msg.IsRead {
				c.UnreadInbox++
			}
		case FolderSent:
			c.Sent++
		case FolderDrafts:
			c.Drafts++
		case FolderSpam:
			c.Spam++
		case FolderArchive:
			c.Archive++
		case FolderTrash:
			c.Trash++
		}
	}
	return c, nil
}

func (m *Manager) ListMessages(workspaceID, mailboxID string, f ListMessagesFilter) ([]Message, FolderCounts, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return nil, FolderCounts{}, errors.New("mailbox not found")
	}

	var counts FolderCounts
	folderFilter := strings.ToLower(strings.TrimSpace(f.Folder))
	query := strings.ToLower(strings.TrimSpace(f.Query))
	labelFilter := strings.ToLower(strings.TrimSpace(f.Label))

	out := make([]Message, 0)
	for _, msg := range m.messages {
		if msg.MailboxID != mailboxID {
			continue
		}
		if msg.IsStarred && msg.Folder != FolderTrash && msg.Folder != FolderSpam {
			counts.Starred++
		}
		switch msg.Folder {
		case FolderInbox:
			counts.Inbox++
			if !msg.IsRead {
				counts.UnreadInbox++
			}
		case FolderSent:
			counts.Sent++
		case FolderDrafts:
			counts.Drafts++
		case FolderSpam:
			counts.Spam++
		case FolderArchive:
			counts.Archive++
		case FolderTrash:
			counts.Trash++
		}

		// Filter application
		if f.Starred || folderFilter == "starred" {
			if !msg.IsStarred || msg.Folder == FolderTrash || msg.Folder == FolderSpam {
				continue
			}
		} else if folderFilter != "" && folderFilter != "all" {
			if msg.Folder != folderFilter {
				continue
			}
		}
		if f.UnreadOnly && msg.IsRead {
			continue
		}
		if labelFilter != "" {
			hasLabel := false
			for _, lb := range msg.Labels {
				if strings.ToLower(lb) == labelFilter {
					hasLabel = true
					break
				}
			}
			if !hasLabel {
				continue
			}
		}
		if query != "" {
			haystack := strings.ToLower(msg.Subject + " " + msg.From + " " + strings.Join(msg.To, " ") + " " + msg.TextBody + " " + strings.Join(msg.Labels, " "))
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		out = append(out, cloneMessage(msg))
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].ReceivedAt.After(out[j].ReceivedAt)
	})
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, counts, nil
}

func (m *Manager) GetThread(workspaceID, mailboxID, threadID string) ([]Message, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return nil, errors.New("mailbox not found")
	}
	out := make([]Message, 0)
	for _, msg := range m.messages {
		if msg.MailboxID == mailboxID && msg.ThreadID == threadID {
			out = append(out, cloneMessage(msg))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ReceivedAt.Before(out[j].ReceivedAt)
	})
	return out, nil
}

func (m *Manager) UpdateMessage(workspaceID, mailboxID, msgID string, patch UpdateMessagePatch) (Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mb, mbOK := m.mailboxes[mailboxID]
	if !mbOK || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return Message{}, errors.New("mailbox not found")
	}
	if mb.Status != "active" {
		return Message{}, errors.New("mailbox is suspended")
	}
	msg, ok := m.messages[msgID]
	if !ok || msg.MailboxID != mailboxID || (workspaceID != "" && msg.WorkspaceID != workspaceID) {
		return Message{}, errors.New("message not found")
	}
	if patch.IsRead != nil {
		msg.IsRead = *patch.IsRead
	}
	if patch.IsStarred != nil {
		msg.IsStarred = *patch.IsStarred
	}
	if patch.Folder != nil {
		f := strings.ToLower(strings.TrimSpace(*patch.Folder))
		if !validFolders[f] {
			return Message{}, fmt.Errorf("invalid folder %q", f)
		}
		if msg.HardFloorLocked && (f == FolderInbox || f == FolderArchive) {
			return Message{}, ErrHardFloorLocked
		}
		msg.Folder = f
	}
	if patch.SetLabels {
		cleaned := make([]string, 0, len(patch.Labels))
		for _, lb := range patch.Labels {
			if t := strings.TrimSpace(lb); t != "" {
				cleaned = append(cleaned, t)
			}
		}
		msg.Labels = cleaned
	}
	msg.UpdatedAt = time.Now().UTC()
	m.markDirtyLocked()
	return cloneMessage(msg), nil
}

func (m *Manager) DeleteMessage(workspaceID, mailboxID, msgID string, permanent bool) (bool, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	msg, ok := m.messages[msgID]
	if !ok || msg.MailboxID != mailboxID || (workspaceID != "" && msg.WorkspaceID != workspaceID) {
		return false, ""
	}
	if permanent || msg.Folder == FolderTrash || msg.Folder == FolderDrafts {
		if mb, exists := m.mailboxes[mailboxID]; exists {
			mb.UsedBytes = maxInt64(0, mb.UsedBytes-msg.SizeBytes)
		}
		delete(m.messages, msgID)
		m.markDirtyLocked()
		return true, "permanently_deleted"
	}
	msg.Folder = FolderTrash
	msg.UpdatedAt = time.Now().UTC()
	m.markDirtyLocked()
	return true, "moved_to_trash"
}

func (m *Manager) EmptyFolder(workspaceID, mailboxID, folder string) (int, error) {
	f := strings.ToLower(strings.TrimSpace(folder))
	if f != FolderTrash && f != FolderSpam {
		return 0, errors.New("only 'trash' or 'spam' folders can be emptied in bulk")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	mb, ok := m.mailboxes[mailboxID]
	if !ok || (workspaceID != "" && mb.WorkspaceID != workspaceID) {
		return 0, errors.New("mailbox not found")
	}
	deleted := 0
	for mid, msg := range m.messages {
		if msg.MailboxID == mailboxID && msg.Folder == f {
			mb.UsedBytes = maxInt64(0, mb.UsedBytes-msg.SizeBytes)
			delete(m.messages, mid)
			deleted++
		}
	}
	if deleted > 0 {
		m.markDirtyLocked()
	}
	return deleted, nil
}

// --- Internal Admin Oversight ---

func (m *Manager) AdminListAll() ([]Mailbox, PlatformSummary) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Mailbox, 0, len(m.mailboxes))
	summary := PlatformSummary{
		TotalMailboxes: len(m.mailboxes),
		TotalAliases:   len(m.aliases),
		TotalMessages:  len(m.messages),
		MaildirEnabled: m.maildirRoot != "",
		MaildirRoot:    m.maildirRoot,
	}
	for _, mb := range m.mailboxes {
		out = append(out, cloneMailbox(mb))
		summary.TotalUsedBytes += mb.UsedBytes
		if mb.Status == "active" {
			summary.ActiveMailboxes++
		} else {
			summary.SuspendedMailboxes++
		}
	}
	for _, msg := range m.messages {
		if msg.Folder == FolderSpam {
			summary.SpamIntercepted++
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Address < out[j].Address
	})
	return out, summary
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
