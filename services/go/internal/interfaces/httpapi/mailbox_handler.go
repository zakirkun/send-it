package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/modules/inbound"
	"github.com/send-it/sendit-core/internal/modules/mailbox"
)

func (s *Server) registerMailboxRoutes(mux *http.ServeMux) {
	// Customer Hosted Mailbox Provisioning, Aliases & Native Linux Config
	mux.HandleFunc("GET /v1/mailboxes", s.handleListMailboxes)
	mux.HandleFunc("POST /v1/mailboxes", s.handleCreateMailbox)
	mux.HandleFunc("GET /v1/mailboxes/linux-config", s.handleExportMailboxLinuxConfig)
	mux.HandleFunc("POST /v1/mailboxes/aliases", s.handleCreateMailboxAlias)
	mux.HandleFunc("DELETE /v1/mailboxes/aliases/{id}", s.handleDeleteMailboxAlias)
	mux.HandleFunc("POST /v1/mailboxes/receive", s.handleReceiveMailboxMessage)
	mux.HandleFunc("GET /v1/mailboxes/{id}", s.handleGetMailbox)
	mux.HandleFunc("PUT /v1/mailboxes/{id}", s.handleUpdateMailbox)
	mux.HandleFunc("DELETE /v1/mailboxes/{id}", s.handleDeleteMailbox)
	mux.HandleFunc("POST /v1/mailboxes/{id}/rotate-password", s.handleRotateMailboxPassword)

	// Webmail Client Endpoints (Folders, Search, Threads, Compose/Send, Drafts, Actions)
	mux.HandleFunc("GET /v1/mailboxes/{id}/messages", s.handleListMailboxMessages)
	mux.HandleFunc("GET /v1/mailboxes/{id}/threads/{threadId}", s.handleGetMailboxThread)
	mux.HandleFunc("POST /v1/mailboxes/{id}/send", s.handleSendFromMailbox)
	mux.HandleFunc("POST /v1/mailboxes/{id}/drafts", s.handleSaveMailboxDraft)
	mux.HandleFunc("PATCH /v1/mailboxes/{id}/messages/{msgId}", s.handlePatchMailboxMessage)
	mux.HandleFunc("DELETE /v1/mailboxes/{id}/messages/{msgId}", s.handleDeleteMailboxMessage)
	mux.HandleFunc("POST /v1/mailboxes/{id}/empty-folder", s.handleEmptyMailboxFolder)

	// Internal Admin Oversight (RBAC + Step-Up MFA Protected)
	mux.HandleFunc("GET /v1/admin/mailboxes", s.handleAdminListMailboxes)
	mux.HandleFunc("PUT /v1/admin/mailboxes/{id}", s.handleAdminUpdateMailbox)
}

func (s *Server) handleListMailboxes(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:read")
	if !ok {
		return
	}
	items := s.mailboxes.ListMailboxes(principal.WorkspaceID)
	aliases := s.mailboxes.ListAliases(principal.WorkspaceID)

	enriched := make([]map[string]any, 0, len(items))
	var totalUsed int64
	var totalQuotaMB int64
	for _, mb := range items {
		counts, _ := s.mailboxes.FolderCounts(principal.WorkspaceID, mb.ID)
		totalUsed += mb.UsedBytes
		totalQuotaMB += mb.QuotaMB
		enriched = append(enriched, map[string]any{
			"mailbox":         mb,
			"counts":          counts,
			"client_settings": s.mailboxes.ClientSettingsFor(mb),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id":   principal.WorkspaceID,
		"count":          len(items),
		"items":          enriched,
		"aliases":        aliases,
		"total_used_bytes": totalUsed,
		"total_quota_mb": totalQuotaMB,
	})
}

func (s *Server) handleCreateMailbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	var req dto.CreateMailboxRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed mailbox creation JSON.")
		return
	}
	local := strings.TrimSpace(req.LocalPart)
	if local == "" && strings.TrimSpace(req.Address) != "" {
		local = strings.TrimSpace(req.Address)
	}
	mb, appPw, err := s.mailboxes.CreateMailbox(
		principal.WorkspaceID,
		local,
		req.Domain,
		req.DisplayName,
		req.QuotaMB,
		req.IsCatchAll,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mailbox_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "mailbox.created", mb.Address, "QuotaMB="+strconv.FormatInt(mb.QuotaMB, 10))
	writeJSON(w, http.StatusCreated, map[string]any{
		"mailbox":         mb,
		"app_password":    appPw,
		"client_settings": s.mailboxes.ClientSettingsFor(mb),
	})
}

func (s *Server) handleGetMailbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:read")
	if !ok {
		return
	}
	mb, found := s.mailboxes.GetMailbox(principal.WorkspaceID, r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Mailbox not found.")
		return
	}
	counts, _ := s.mailboxes.FolderCounts(principal.WorkspaceID, mb.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox":         mb,
		"counts":          counts,
		"client_settings": s.mailboxes.ClientSettingsFor(mb),
	})
}

func (s *Server) handleUpdateMailbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	var req dto.UpdateMailboxRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed mailbox update JSON.")
		return
	}
	updated, err := s.mailboxes.UpdateMailbox(
		principal.WorkspaceID,
		r.PathValue("id"),
		req.DisplayName,
		req.QuotaMB,
		req.IsCatchAll,
		req.AutoReplyEnabled,
		req.AutoReplySubject,
		req.AutoReplyBody,
		req.SignatureHTML,
		req.Status,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mailbox_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "mailbox.updated", updated.Address, "Status="+updated.Status)
	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox":         updated,
		"client_settings": s.mailboxes.ClientSettingsFor(updated),
	})
}

func (s *Server) handleDeleteMailbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !s.mailboxes.DeleteMailbox(principal.WorkspaceID, id) {
		writeError(w, http.StatusNotFound, "not_found", "Mailbox not found.")
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "mailbox.deleted", id, "Removed mailbox and aliases")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleRotateMailboxPassword(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	mb, appPw, err := s.mailboxes.RotateAppPassword(principal.WorkspaceID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "mailbox.password_rotated", mb.Address, "IMAP/SMTP app password rotated")
	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox":         mb,
		"app_password":    appPw,
		"client_settings": s.mailboxes.ClientSettingsFor(mb),
	})
}

func (s *Server) handleCreateMailboxAlias(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	var req dto.CreateMailboxAliasRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed alias payload.")
		return
	}
	al, err := s.mailboxes.CreateAlias(principal.WorkspaceID, req.SourceAddress, req.TargetMailboxID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "alias_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "mailbox.alias_created", al.SourceAddress, "Target="+al.TargetAddress)
	writeJSON(w, http.StatusCreated, al)
}

func (s *Server) handleDeleteMailboxAlias(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !s.mailboxes.DeleteAlias(principal.WorkspaceID, id) {
		writeError(w, http.StatusNotFound, "not_found", "Alias not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleExportMailboxLinuxConfig(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "domains:manage")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.mailboxes.ExportLinuxConfig(principal.WorkspaceID))
}

func (s *Server) handleListMailboxMessages(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:read")
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	items, counts, err := s.mailboxes.ListMessages(principal.WorkspaceID, r.PathValue("id"), mailbox.ListMessagesFilter{
		Folder:     q.Get("folder"),
		Query:      q.Get("q"),
		Starred:    strings.EqualFold(q.Get("starred"), "true"),
		UnreadOnly: strings.EqualFold(q.Get("unread"), "true"),
		Label:      q.Get("label"),
		Limit:      limit,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":  len(items),
		"items":  items,
		"counts": counts,
	})
}

func (s *Server) handleGetMailboxThread(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:read")
	if !ok {
		return
	}
	msgs, err := s.mailboxes.GetThread(principal.WorkspaceID, r.PathValue("id"), r.PathValue("threadId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"thread_id": r.PathValue("threadId"),
		"count":     len(msgs),
		"messages":  msgs,
	})
}

func (s *Server) handleSendFromMailbox(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if tp.AutoFrozen || tp.AdminFrozen {
		writeError(w, http.StatusUnprocessableEntity, "workspace_frozen", tp.FreezeReason)
		return
	}
	mb, found := s.mailboxes.GetMailbox(principal.WorkspaceID, r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Mailbox not found.")
		return
	}
	if mb.Status != "active" {
		writeError(w, http.StatusForbidden, "mailbox_suspended", "This mailbox is currently suspended and cannot send mail.")
		return
	}
	var req dto.SendMailboxMessageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed send payload.")
		return
	}
	if len(req.To) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_payload", "At least one recipient in 'to' is required.")
		return
	}
	allRecipients := make([]string, 0, len(req.To)+len(req.CC)+len(req.BCC))
	allRecipients = append(allRecipients, req.To...)
	allRecipients = append(allRecipients, req.CC...)
	allRecipients = append(allRecipients, req.BCC...)
	if !s.enforceRateLimit(w, principal, len(allRecipients)) {
		return
	}
	if strings.TrimSpace(req.Subject) == "" {
		req.Subject = "(no subject)"
	}

	// Combine signature if HTML body supplied or construct clean HTML from text
	htmlBody := strings.TrimSpace(req.HTMLBody)
	if htmlBody == "" && strings.TrimSpace(req.TextBody) != "" {
		htmlBody = "<p>" + strings.ReplaceAll(strings.TrimSpace(req.TextBody), "\n", "<br/>") + "</p>"
	}
	if mb.SignatureHTML != "" && !strings.Contains(htmlBody, mb.SignatureHTML) {
		htmlBody = htmlBody + "<div class=\"sendit-signature\">" + mb.SignatureHTML + "</div>"
	}

	fromHeader := fmt.Sprintf("%s <%s>", mb.DisplayName, mb.Address)

	dispatchRes, statusCode, err := s.processSingleEmail(r.Context(), principal, dto.SendEmailRequest{
		Stream:      "tx-default",
		From:        fromHeader,
		To:          allRecipients,
		Subject:     req.Subject,
		HTML:        htmlBody,
		Text:        req.TextBody,
		Attachments: req.Attachments,
	}, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", err.Error())
		return
	}

	verdict := "pass"
	var spamScore, aiPhishScore float64
	switch gv := dispatchRes["guard"].(type) {
	case guard.GuardVerdict:
		if gv.Verdict != "" {
			verdict = gv.Verdict
		}
		spamScore = gv.SpamScore
		aiPhishScore = gv.AIPhishScore
	case *guard.GuardVerdict:
		if gv != nil {
			if gv.Verdict != "" {
				verdict = gv.Verdict
			}
			spamScore = gv.SpamScore
			aiPhishScore = gv.AIPhishScore
		}
	case map[string]any:
		if v, ok := gv["verdict"].(string); ok && v != "" {
			verdict = v
		}
		if sc, ok := gv["spam_score"].(float64); ok {
			spamScore = sc
		}
		if ps, ok := gv["ai_phish_score"].(float64); ok {
			aiPhishScore = ps
		}
	}

	// If blocked, frozen, quota-rejected, or Guard-quarantined/suppressed, NEVER record as Sent and NEVER locally deliver!
	dispatchStatus := strings.ToLower(strings.TrimSpace(asString(dispatchRes["status"])))
	if statusCode >= 400 || dispatchStatus != "queued" || verdict != "pass" {
		writeJSON(w, statusCode, dispatchRes)
		return
	}

	msgHdr := fmt.Sprintf("<%s@%s>", strings.TrimSpace(asString(dispatchRes["id"])), mb.Domain)
	sentMsg, err := s.mailboxes.RecordSent(
		principal.WorkspaceID,
		mb.ID,
		req.To,
		req.CC,
		req.BCC,
		req.Subject,
		req.TextBody,
		htmlBody,
		req.InReplyTo,
		req.ThreadID,
		msgHdr,
		verdict,
		spamScore,
		aiPhishScore,
		req.DraftID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "mailbox_store_error", err.Error())
		return
	}

	// Internal local delivery ONLY after passing full 4-Layer Guard + Policy Studio!
	localDelivered, _ := s.mailboxes.DeliverInbound(mailbox.DeliverInboundInput{
		WorkspaceID:  "", // Allow cross-mailbox local delivery across hosted domains
		From:         fromHeader,
		To:           req.To,
		CC:           req.CC,
		Subject:      req.Subject,
		MessageIDHdr: msgHdr,
		InReplyTo:    req.InReplyTo,
		TextBody:     req.TextBody,
		HTMLBody:     htmlBody,
		GuardVerdict: verdict,
		SpamScore:    spamScore,
		AIPhishScore: aiPhishScore,
	})

	writeJSON(w, statusCode, map[string]any{
		"message":               sentMsg,
		"dispatch":              dispatchRes,
		"local_delivered_count": len(localDelivered),
	})
}

func (s *Server) handleSaveMailboxDraft(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	var req dto.SaveMailboxDraftRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed draft JSON.")
		return
	}
	draft, err := s.mailboxes.SaveDraft(
		principal.WorkspaceID,
		r.PathValue("id"),
		req.DraftID,
		req.To,
		req.CC,
		req.Subject,
		req.TextBody,
		req.HTMLBody,
		req.InReplyTo,
		req.ThreadID,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

func (s *Server) handlePatchMailboxMessage(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	var req dto.PatchMailboxMessageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed message patch JSON.")
		return
	}
	updated, err := s.mailboxes.UpdateMessage(principal.WorkspaceID, r.PathValue("id"), r.PathValue("msgId"), mailbox.UpdateMessagePatch{
		IsRead:    req.IsRead,
		IsStarred: req.IsStarred,
		Folder:    req.Folder,
		Labels:    req.Labels,
		SetLabels: req.SetLabels || req.Labels != nil,
	})
	if err != nil {
		if errors.Is(err, mailbox.ErrHardFloorLocked) {
			writeError(w, http.StatusUnprocessableEntity, "guard_hard_floor_locked", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "message_update_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteMailboxMessage(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	permanent := strings.EqualFold(r.URL.Query().Get("permanent"), "true")
	okDel, action := s.mailboxes.DeleteMessage(principal.WorkspaceID, r.PathValue("id"), r.PathValue("msgId"), permanent)
	if !okDel {
		writeError(w, http.StatusNotFound, "not_found", "Message not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "action": action})
}

func (s *Server) handleEmptyMailboxFolder(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	var req dto.EmptyMailboxFolderRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Folder) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'folder' ('trash' or 'spam') is required.")
		return
	}
	n, err := s.mailboxes.EmptyFolder(principal.WorkspaceID, r.PathValue("id"), req.Folder)
	if err != nil {
		writeError(w, http.StatusBadRequest, "empty_folder_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"emptied": n, "folder": req.Folder})
}

func (s *Server) handleReceiveMailboxMessage(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "emails:send")
	if !ok {
		return
	}
	var req dto.ReceiveMailboxMessageRequest
	if err := decodeJSONWithLimit(w, r, 15<<20, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed inbound receive JSON.")
		return
	}

	var in mailbox.DeliverInboundInput
	in.WorkspaceID = principal.WorkspaceID

	if strings.TrimSpace(req.RawMIME) != "" {
		parsed, err := inbound.ParseRawMIME(principal.WorkspaceID, req.RawMIME)
		if err != nil {
			writeError(w, http.StatusBadRequest, "mime_parse_error", err.Error())
			return
		}
		in.From = parsed.From
		in.To = parsed.To
		in.Subject = parsed.Subject
		in.MessageIDHdr = parsed.MessageIDHdr
		in.InReplyTo = parsed.InReplyTo
		in.TextBody = parsed.TextBody
		in.HTMLBody = parsed.HTMLBody
		in.RawMIME = req.RawMIME
		for _, a := range parsed.Attachments {
			in.Attachments = append(in.Attachments, mailbox.Attachment{
				Filename: a.Filename, ContentType: a.ContentType, SizeBytes: a.SizeBytes,
			})
		}
	} else {
		if len(req.To) == 0 || strings.TrimSpace(req.From) == "" {
			writeError(w, http.StatusBadRequest, "invalid_payload", "Provide either 'raw_mime' or 'from' + 'to'.")
			return
		}
		in.From = req.From
		in.To = req.To
		in.Subject = req.Subject
		in.TextBody = req.TextBody
		in.HTMLBody = req.HTMLBody
		in.InReplyTo = req.InReplyTo
		if strings.TrimSpace(req.Attachment) != "" {
			in.Attachments = append(in.Attachments, mailbox.Attachment{
				Filename: strings.TrimSpace(req.Attachment), ContentType: "application/octet-stream", SizeBytes: 65536,
			})
		}
	}

	// Evaluate inbound email through unified Hard Safety Floor + 4-Layer Guard + Policy Studio (fail-safe to Spam on error!)
	attMeta := make([]guard.AttachmentMeta, 0, len(in.Attachments))
	for _, a := range in.Attachments {
		attMeta = append(attMeta, guard.AttachmentMeta{
			Filename: a.Filename, ContentType: a.ContentType, SizeBytes: a.SizeBytes,
		})
	}
	verdict, engineDegraded := s.evaluateInboundGuard(r.Context(), guard.EvaluateRequest{
		WorkspaceID: principal.WorkspaceID,
		TrustTier:   principal.TrustTier,
		StreamType:  "transactional",
		From:        in.From,
		To:          in.To,
		Subject:     in.Subject,
		HTML:        in.HTMLBody,
		Text:        in.TextBody,
		Attachments: attMeta,
		DryRun:      true,
	})
	in.GuardVerdict = verdict.Verdict
	in.HardFloorLocked = guard.IsHardFloorBlock(verdict)
	in.SpamScore = verdict.SpamScore
	in.AIPhishScore = verdict.AIPhishScore
	for _, sym := range verdict.TriggeredSymbols {
		in.GuardSymbols = append(in.GuardSymbols, sym.Name)
	}

	delivered, err := s.mailboxes.DeliverInbound(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, "delivery_error", err.Error())
		return
	}
	if len(delivered) == 0 {
		writeError(w, http.StatusNotFound, "no_matching_mailbox", "No active hosted mailbox, alias, or catch-all matched the recipient address.")
		return
	}
	if verdict.Verdict == "block" || verdict.Verdict == "quarantine" {
		s.webhooks.Emit(principal.WorkspaceID, "guard.inbound_"+verdict.Verdict, map[string]any{
			"from":              in.From,
			"to":                in.To,
			"subject":           in.Subject,
			"verdict":           verdict.Verdict,
			"hard_floor_locked": in.HardFloorLocked,
			"engine_degraded":   engineDegraded,
			"spam_score":        verdict.SpamScore,
			"ai_phish_score":    verdict.AIPhishScore,
		})
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"delivered_count": len(delivered),
		"messages":        delivered,
		"guard":           verdict,
		"guard_degraded":  engineDegraded,
	})
}

// --- Internal Admin Oversight Handlers ---

func (s *Server) handleAdminListMailboxes(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.authenticateAdmin(w, r, "admin:mailboxes:read", false); !ok {
		return
	}
	items, summary := s.mailboxes.AdminListAll()
	writeJSON(w, http.StatusOK, map[string]any{
		"summary": summary,
		"count":   len(items),
		"items":   items,
	})
}

func (s *Server) handleAdminUpdateMailbox(w http.ResponseWriter, r *http.Request) {
	adminUser, _, ok := s.authenticateAdmin(w, r, "admin:mailboxes:manage", true)
	if !ok {
		return
	}
	var req dto.UpdateMailboxRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed admin mailbox update JSON.")
		return
	}
	updated, err := s.mailboxes.UpdateMailbox(
		"",
		r.PathValue("id"),
		req.DisplayName,
		req.QuotaMB,
		req.IsCatchAll,
		req.AutoReplyEnabled,
		req.AutoReplySubject,
		req.AutoReplyBody,
		req.SignatureHTML,
		req.Status,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mailbox_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(platformAdminAuditScope, adminUser.Email, "admin.mailbox.updated", updated.Address,
		fmt.Sprintf("Status=%s QuotaMB=%d", updated.Status, updated.QuotaMB))
	writeJSON(w, http.StatusOK, updated)
}
