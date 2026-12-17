package automations

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

type Step struct {
	Order        int    `json:"order"`
	Type         string `json:"type"` // send_email | delay
	DelayMinutes int    `json:"delay_minutes,omitempty"`
	From         string `json:"from,omitempty"`
	Subject      string `json:"subject,omitempty"`
	HTMLBody     string `json:"html_body,omitempty"`
	TextBody     string `json:"text_body,omitempty"`
}

type Workflow struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspace_id"`
	Name         string    `json:"name"`
	TriggerEvent string    `json:"trigger_event"` // e.g. user.signed_up, cart.abandoned
	Active       bool      `json:"active"`
	Steps        []Step    `json:"steps"`
	RunCount     int       `json:"run_count"`
	CreatedAt    time.Time `json:"created_at"`
}

type StepExecution struct {
	StepOrder   int        `json:"step_order"`
	Type        string     `json:"type"`
	Status      string     `json:"status"` // executed | scheduled | blocked | skipped
	MessageID   string     `json:"message_id,omitempty"`
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`
	Detail      string     `json:"detail,omitempty"`
}

type WorkflowRun struct {
	ID           string            `json:"id"`
	WorkflowID   string            `json:"workflow_id"`
	WorkflowName string            `json:"workflow_name"`
	WorkspaceID  string            `json:"workspace_id"`
	TriggerEvent string            `json:"trigger_event"`
	Recipient    string            `json:"recipient"`
	Properties   map[string]string `json:"properties,omitempty"`
	Steps        []StepExecution   `json:"steps"`
	StartedAt    time.Time         `json:"started_at"`
}

type StepSendFn func(from, to, subject, htmlBody, textBody string) (messageID string, status string, detail string)

type Manager struct {
	mu        sync.RWMutex
	workflows map[string]*Workflow
	runs      map[string][]WorkflowRun
}

func NewManager() *Manager {
	return &Manager{
		workflows: make(map[string]*Workflow),
		runs:      make(map[string][]WorkflowRun),
	}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (m *Manager) CreateWorkflow(workspaceID, name, triggerEvent string, steps []Step) (Workflow, error) {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(triggerEvent) == "" {
		return Workflow{}, errors.New("workflow name and trigger_event are required")
	}
	if len(steps) == 0 {
		return Workflow{}, errors.New("at least one workflow step is required")
	}
	for i := range steps {
		steps[i].Order = i + 1
		if steps[i].Type == "" {
			steps[i].Type = "send_email"
		}
	}
	wf := &Workflow{
		ID:           newID("wf"),
		WorkspaceID:  workspaceID,
		Name:         strings.TrimSpace(name),
		TriggerEvent: strings.ToLower(strings.TrimSpace(triggerEvent)),
		Active:       true,
		Steps:        steps,
		CreatedAt:    time.Now().UTC(),
	}
	m.mu.Lock()
	m.workflows[wf.ID] = wf
	m.mu.Unlock()
	return *wf, nil
}

func (m *Manager) ListWorkflows(workspaceID string) []Workflow {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Workflow, 0)
	for _, wf := range m.workflows {
		if wf.WorkspaceID == workspaceID {
			out = append(out, *wf)
		}
	}
	return out
}

func (m *Manager) ListRuns(workspaceID string) []WorkflowRun {
	m.mu.RLock()
	defer m.mu.RUnlock()
	list := m.runs[workspaceID]
	out := make([]WorkflowRun, len(list))
	copy(out, list)
	return out
}

// TriggerEvent matches all active workflows for the event name, executes immediate email steps
// via sendFn, and schedules downstream steps after any delay node.
func (m *Manager) TriggerEvent(workspaceID, eventName, recipient string, props map[string]string, sendFn StepSendFn) []WorkflowRun {
	evKey := strings.ToLower(strings.TrimSpace(eventName))
	m.mu.RLock()
	matched := make([]*Workflow, 0)
	for _, wf := range m.workflows {
		if wf.WorkspaceID == workspaceID && wf.Active && wf.TriggerEvent == evKey {
			matched = append(matched, wf)
		}
	}
	m.mu.RUnlock()

	results := make([]WorkflowRun, 0, len(matched))
	for _, wf := range matched {
		now := time.Now().UTC()
		run := WorkflowRun{
			ID:           newID("wfr"),
			WorkflowID:   wf.ID,
			WorkflowName: wf.Name,
			WorkspaceID:  workspaceID,
			TriggerEvent: evKey,
			Recipient:    strings.TrimSpace(recipient),
			Properties:   props,
			Steps:        make([]StepExecution, 0, len(wf.Steps)),
			StartedAt:    now,
		}

		accumulatedDelay := time.Duration(0)
		for _, st := range wf.Steps {
			if st.Type == "delay" {
				delayDur := time.Duration(st.DelayMinutes) * time.Minute
				accumulatedDelay += delayDur
				sched := now.Add(accumulatedDelay)
				run.Steps = append(run.Steps, StepExecution{
					StepOrder:   st.Order,
					Type:        "delay",
					Status:      "scheduled",
					ScheduledAt: &sched,
					Detail:      "Waiting before subsequent drip step",
				})
				continue
			}

			subj := renderProps(st.Subject, recipient, props)
			html := renderProps(st.HTMLBody, recipient, props)
			text := renderProps(st.TextBody, recipient, props)

			if accumulatedDelay > 0 {
				sched := now.Add(accumulatedDelay)
				run.Steps = append(run.Steps, StepExecution{
					StepOrder:   st.Order,
					Type:        "send_email",
					Status:      "scheduled",
					ScheduledAt: &sched,
					Detail:      "Scheduled drip email: " + subj,
				})
				continue
			}

			msgID, status, detail := sendFn(st.From, recipient, subj, html, text)
			run.Steps = append(run.Steps, StepExecution{
				StepOrder: st.Order,
				Type:      "send_email",
				Status:    status,
				MessageID: msgID,
				Detail:    detail,
			})
		}

		m.mu.Lock()
		wf.RunCount++
		m.runs[workspaceID] = append([]WorkflowRun{run}, m.runs[workspaceID]...)
		if len(m.runs[workspaceID]) > 100 {
			m.runs[workspaceID] = m.runs[workspaceID][:100]
		}
		m.mu.Unlock()
		results = append(results, run)
	}
	return results
}

func renderProps(tmpl, recipient string, props map[string]string) string {
	out := strings.ReplaceAll(tmpl, "{{email}}", recipient)
	for k, v := range props {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
		out = strings.ReplaceAll(out, "{{event."+k+"}}", v)
	}
	return out
}
