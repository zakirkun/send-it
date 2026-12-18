package usecase

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

// QuarantineRecorder persists quarantined SMTP submissions so they are never silently blackholed.
type QuarantineRecorder interface {
	AddQuarantine(item messaging.QuarantineItem) messaging.QuarantineItem
}

// SMTPSubmissionUseCase orchestrates MIME extraction, Send-It Guard evaluation,
// and asynchronous dispatch to the Native Linux MTA driver for SMTP submissions.
type SMTPSubmissionUseCase struct {
	guard      guard.Evaluator
	mailer     *mta.Mailer
	quarantine QuarantineRecorder
	logger     *slog.Logger
}

func NewSMTPSubmissionUseCase(
	guardEvaluator guard.Evaluator,
	mailer *mta.Mailer,
	logger *slog.Logger,
) *SMTPSubmissionUseCase {
	if mailer == nil {
		mailer = mta.New(mta.Config{Driver: mta.DriverNoop})
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &SMTPSubmissionUseCase{
		guard:  guardEvaluator,
		mailer: mailer,
		logger: logger,
	}
}

// WithQuarantineStore attaches a durable/shared quarantine recorder for held SMTP messages.
func (u *SMTPSubmissionUseCase) WithQuarantineStore(q QuarantineRecorder) *SMTPSubmissionUseCase {
	u.quarantine = q
	return u
}

func (u *SMTPSubmissionUseCase) Execute(ctx context.Context, req dto.SMTPSubmissionRequest) dto.SMTPSubmissionResult {
	parsed, err := mail.ReadMessage(strings.NewReader(req.RawData))
	subject := "(no subject)"
	bodyText := ""
	bodyHTML := ""
	headers := make(map[string]string)
	var attachments []guard.AttachmentMeta
	stream := "tx-default"

	if err == nil {
		if subj := parsed.Header.Get("Subject"); subj != "" {
			subject = subj
		}
		if st := strings.TrimSpace(parsed.Header.Get("X-SendIt-Stream")); st != "" {
			stream = st
		}
		// Never trust client-supplied X-SendIt-Guard-Mode or internal routing headers.
		for k, vals := range parsed.Header {
			lower := strings.ToLower(k)
			if strings.HasPrefix(lower, "x-sendit-guard") || strings.HasPrefix(lower, "x-sendit-trust") {
				continue
			}
			if len(vals) > 0 {
				headers[k] = vals[0]
			}
		}
		bodyText, bodyHTML, attachments = extractSMTPParts(parsed.Header.Get("Content-Type"), parsed.Body, 0)
	} else {
		bodyText = req.RawData
	}

	streamType := "transactional"
	if strings.HasPrefix(strings.ToLower(stream), "mkt") {
		streamType = "broadcast"
	}

	evalCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	verdict, evalErr := u.guard.Evaluate(evalCtx, guard.EvaluateRequest{
		WorkspaceID: req.WorkspaceID,
		TrustTier:   req.TrustTier,
		StreamType:  streamType,
		GuardMode:   "", // Server policy only; never client-overridable via SMTP headers
		From:        req.MailFrom,
		To:          req.Recipients,
		Subject:     subject,
		HTML:        bodyHTML,
		Text:        bodyText,
		Headers:     headers,
		Attachments: attachments,
		DryRun:      false,
	})
	if evalErr != nil {
		return dto.SMTPSubmissionResult{
			SMTPCode:    451,
			SMTPMessage: "4.3.0 Send-It Guard temporarily unavailable, please retry",
		}
	}

	if verdict.Verdict == "block" {
		return dto.SMTPSubmissionResult{
			SMTPCode: 550,
			SMTPMessage: fmt.Sprintf("5.7.1 Blocked by Send-It Guard (layer=%s, spam=%.1f, ai=%.2f)",
				verdict.TriggerLayer, verdict.SpamScore, verdict.AIPhishScore),
			Verdict: verdict.Verdict,
		}
	}

	if verdict.Verdict == "suppressed" {
		return dto.SMTPSubmissionResult{
			SMTPCode:    550,
			SMTPMessage: "5.1.1 Recipient address is suppressed by Send-It Guard",
			Verdict:     verdict.Verdict,
		}
	}

	msgID := messaging.NewMessageID()
	if verdict.Verdict == "quarantine" {
		if u.quarantine == nil {
			// Fail safe instead of returning 250 OK and silently dropping the email.
			return dto.SMTPSubmissionResult{
				SMTPCode:    451,
				SMTPMessage: "4.7.1 Message held for review; quarantine storage unavailable, please retry",
				Verdict:     verdict.Verdict,
			}
		}
		u.quarantine.AddQuarantine(messaging.QuarantineItem{
			ID:           messaging.NewQuarantineID(),
			MessageID:    msgID,
			WorkspaceID:  req.WorkspaceID,
			From:         req.MailFrom,
			To:           append([]string(nil), req.Recipients...),
			Subject:      subject,
			HTMLBody:     bodyHTML,
			TextBody:     bodyText,
			Status:       "pending_review",
			TriggerLayer: verdict.TriggerLayer,
			SpamScore:        verdict.SpamScore,
			AIPhishScore:     verdict.AIPhishScore,
			AIThreatCategory: verdict.AIThreatCategory,
			CreatedAt:        time.Now().UTC(),
		})
		return dto.SMTPSubmissionResult{
			SMTPCode:    250,
			SMTPMessage: fmt.Sprintf("2.0.0 OK quarantined as %s (guard=quarantine)", msgID),
			MessageID:   msgID,
			Verdict:     verdict.Verdict,
		}
	}

	if verdict.Verdict == "pass" && u.mailer.Driver() != mta.DriverNoop {
		rawCopy := []byte(req.RawData)
		rcptCopy := append([]string(nil), req.Recipients...)
		go func() {
			sendCtx, sendCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer sendCancel()
			if _, sendErr := u.mailer.Send(sendCtx, mta.Message{
				From:      req.MailFrom,
				To:        rcptCopy,
				Subject:   subject,
				TextBody:  bodyText,
				HTMLBody:  bodyHTML,
				RawMIME:   rawCopy, // Preserve submitted MIME/HTML/attachments verbatim without header duplication
				Stream:    stream,
				TrustTier: req.TrustTier,
				Headers:   headers,
			}); sendErr != nil {
				u.logger.Warn("smtp-ingress native delivery failed", "message_id", msgID, "driver", u.mailer.Driver(), "error", sendErr)
			}
		}()
	}

	return dto.SMTPSubmissionResult{
		SMTPCode:    250,
		SMTPMessage: fmt.Sprintf("2.0.0 OK queued as %s (guard=%s, driver=%s)", msgID, verdict.Verdict, u.mailer.Driver()),
		MessageID:   msgID,
		Verdict:     verdict.Verdict,
	}
}

func extractSMTPParts(contentType string, body io.Reader, depth int) (string, string, []guard.AttachmentMeta) {
	if depth > 4 {
		return "", "", nil
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		b, _ := io.ReadAll(io.LimitReader(body, 2<<20))
		return string(b), "", nil
	}
	lowerType := strings.ToLower(mediaType)
	if strings.HasPrefix(lowerType, "multipart/") && params["boundary"] != "" {
		mr := multipart.NewReader(body, params["boundary"])
		var textBuf, htmlBuf strings.Builder
		var atts []guard.AttachmentMeta
		for i := 0; i < 64; i++ {
			part, pErr := mr.NextPart()
			if pErr != nil {
				break
			}
			partCT := part.Header.Get("Content-Type")
			filename := part.FileName()
			if filename != "" {
				n, _ := io.Copy(io.Discard, io.LimitReader(part, 26<<20))
				atts = append(atts, guard.AttachmentMeta{
					Filename:    filename,
					ContentType: partCT,
					SizeBytes:   int(n),
				})
				_ = part.Close()
				continue
			}
			t, h, subAtts := extractSMTPParts(partCT, part, depth+1)
			_ = part.Close()
			if t != "" {
				if textBuf.Len() > 0 {
					textBuf.WriteString("\n")
				}
				textBuf.WriteString(t)
			}
			if h != "" {
				if htmlBuf.Len() > 0 {
					htmlBuf.WriteString("\n")
				}
				htmlBuf.WriteString(h)
			}
			atts = append(atts, subAtts...)
		}
		return textBuf.String(), htmlBuf.String(), atts
	}

	b, _ := io.ReadAll(io.LimitReader(body, 2<<20))
	if lowerType == "text/html" {
		return "", string(b), nil
	}
	if strings.HasPrefix(lowerType, "text/") || lowerType == "" {
		return string(b), "", nil
	}
	return "", "", []guard.AttachmentMeta{{
		Filename:    params["name"],
		ContentType: lowerType,
		SizeBytes:   len(b),
	}}
}
