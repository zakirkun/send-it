package usecase

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

// SMTPSubmissionUseCase orchestrates MIME extraction, Send-It Guard evaluation,
// and asynchronous dispatch to the Native Linux MTA driver for SMTP submissions.
type SMTPSubmissionUseCase struct {
	guard  guard.Evaluator
	mailer *mta.Mailer
	logger *slog.Logger
}

func NewSMTPSubmissionUseCase(
	guardEvaluator guard.Evaluator,
	mailer *mta.Mailer,
	logger *slog.Logger,
) *SMTPSubmissionUseCase {
	if mailer == nil {
		mailer = mta.New(mta.Config{Driver: mta.DriverNoop})
	}
	return &SMTPSubmissionUseCase{
		guard:  guardEvaluator,
		mailer: mailer,
		logger: logger,
	}
}

func (u *SMTPSubmissionUseCase) Execute(ctx context.Context, req dto.SMTPSubmissionRequest) dto.SMTPSubmissionResult {
	parsed, err := mail.ReadMessage(strings.NewReader(req.RawData))
	subject := "(no subject)"
	bodyText := req.RawData
	headers := make(map[string]string)
	stream := "tx-default"
	guardMode := ""

	if err == nil {
		if subj := parsed.Header.Get("Subject"); subj != "" {
			subject = subj
		}
		if st := parsed.Header.Get("X-SendIt-Stream"); st != "" {
			stream = st
		}
		guardMode = parsed.Header.Get("X-SendIt-Guard-Mode")
		for k, vals := range parsed.Header {
			if len(vals) > 0 {
				headers[k] = vals[0]
			}
		}
		if bodyBytes, readErr := io.ReadAll(io.LimitReader(parsed.Body, 2<<20)); readErr == nil {
			bodyText = string(bodyBytes)
		}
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
		GuardMode:   guardMode,
		From:        req.MailFrom,
		To:          req.Recipients,
		Subject:     subject,
		Text:        bodyText,
		Headers:     headers,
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

	msgID := messaging.NewMessageID()
	if verdict.Verdict == "pass" && u.mailer.Driver() != mta.DriverNoop {
		go func() {
			sendCtx, sendCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer sendCancel()
			if _, sendErr := u.mailer.Send(sendCtx, mta.Message{
				From:      req.MailFrom,
				To:        req.Recipients,
				Subject:   subject,
				TextBody:  bodyText,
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
