package inbound

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"sync"
	"time"
)

type AttachmentInfo struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int    `json:"size_bytes"`
}

type ParsedMessage struct {
	ID            string           `json:"id"`
	WorkspaceID   string           `json:"workspace_id"`
	From          string           `json:"from"`
	To            []string         `json:"to"`
	Subject       string           `json:"subject"`
	MessageIDHdr  string           `json:"message_id_header,omitempty"`
	InReplyTo     string           `json:"in_reply_to,omitempty"`
	TextBody      string           `json:"text_body"`
	HTMLBody      string           `json:"html_body,omitempty"`
	Attachments   []AttachmentInfo `json:"attachments,omitempty"`
	GuardVerdict  string           `json:"guard_verdict"`
	SpamScore     float64          `json:"spam_score"`
	AIPhishScore  float64          `json:"ai_phish_score"`
	ReceivedAt    time.Time        `json:"received_at"`
}

type Store struct {
	mu       sync.RWMutex
	messages map[string][]ParsedMessage
}

func NewStore() *Store {
	return &Store{messages: make(map[string][]ParsedMessage)}
}

// ParseRawMIME extracts headers, plain-text, HTML, and attachment metadata from an RFC 5322 email.
func ParseRawMIME(workspaceID, rawMIME string) (ParsedMessage, error) {
	msg, err := mail.ReadMessage(strings.NewReader(rawMIME))
	if err != nil {
		return ParsedMessage{}, fmt.Errorf("parse inbound MIME: %w", err)
	}

	b := make([]byte, 8)
	_, _ = rand.Read(b)

	parsed := ParsedMessage{
		ID:           "inb_" + hex.EncodeToString(b),
		WorkspaceID:  workspaceID,
		From:         strings.TrimSpace(msg.Header.Get("From")),
		Subject:      strings.TrimSpace(msg.Header.Get("Subject")),
		MessageIDHdr: strings.TrimSpace(msg.Header.Get("Message-ID")),
		InReplyTo:    strings.TrimSpace(msg.Header.Get("In-Reply-To")),
		ReceivedAt:   time.Now().UTC(),
	}
	if toHdr := msg.Header.Get("To"); toHdr != "" {
		for _, part := range strings.Split(toHdr, ",") {
			if p := strings.TrimSpace(part); p != "" {
				parsed.To = append(parsed.To, p)
			}
		}
	}

	ct := msg.Header.Get("Content-Type")
	if ct == "" {
		body, _ := io.ReadAll(io.LimitReader(msg.Body, 4<<20))
		parsed.TextBody = strings.TrimSpace(string(body))
		return parsed, nil
	}

	mediaType, params, err := mime.ParseMediaType(ct)
	if err != nil {
		body, _ := io.ReadAll(io.LimitReader(msg.Body, 4<<20))
		parsed.TextBody = strings.TrimSpace(string(body))
		return parsed, nil
	}

	if strings.HasPrefix(mediaType, "multipart/") && params["boundary"] != "" {
		mr := multipart.NewReader(msg.Body, params["boundary"])
		for {
			part, pErr := mr.NextPart()
			if pErr == io.EOF {
				break
			}
			if pErr != nil {
				break
			}
			partData, _ := io.ReadAll(io.LimitReader(part, 10<<20))
			partCT := part.Header.Get("Content-Type")
			if fname := part.FileName(); fname != "" {
				parsed.Attachments = append(parsed.Attachments, AttachmentInfo{
					Filename:    fname,
					ContentType: partCT,
					SizeBytes:   len(partData),
				})
				continue
			}
			lowerCT := strings.ToLower(partCT)
			if strings.Contains(lowerCT, "text/html") {
				parsed.HTMLBody = strings.TrimSpace(string(partData))
			} else {
				parsed.TextBody = strings.TrimSpace(string(partData))
			}
		}
	} else {
		body, _ := io.ReadAll(io.LimitReader(msg.Body, 4<<20))
		if strings.Contains(strings.ToLower(mediaType), "text/html") {
			parsed.HTMLBody = strings.TrimSpace(string(body))
		} else {
			parsed.TextBody = strings.TrimSpace(string(body))
		}
	}

	return parsed, nil
}

func (s *Store) Save(msg ParsedMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := append([]ParsedMessage{msg}, s.messages[msg.WorkspaceID]...)
	if len(list) > 100 {
		list = list[:100]
	}
	s.messages[msg.WorkspaceID] = list
}

func (s *Store) List(workspaceID string) []ParsedMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.messages[workspaceID]
	out := make([]ParsedMessage, len(list))
	copy(out, list)
	return out
}
