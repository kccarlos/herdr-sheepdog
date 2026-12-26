package supervisor

import (
	"context"
	"errors"

	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// LastMessage is what an agent wrote last, for the user's own paired
// screens (GET /api/agents/{pane_id}/message).
//
// It is the one place that lets a worker's words out whole. No model gets
// them: the orchestrator's copy is the journal's, scrubbed and at most
// journalAssistantRunes long, and nothing here writes to the row, the state
// file or the log.
type LastMessage struct {
	Text string `json:"text"`
	// Cut is set when Text is not all of it (workerlog.Message).
	Cut bool `json:"cut,omitempty"`
}

// Reasons a last message cannot be shown, beside workerlog's.
const (
	reasonNoAgent = "no_agent"
	reasonRemote  = "remote"
	reasonEmpty   = "empty"
)

// messageWhy is what the person reads for each reason.
var messageWhy = map[string]string{
	reasonNoAgent:               "This agent is not running any more.",
	reasonRemote:                "This agent runs on another computer, and so does its record. Read it in its terminal.",
	reasonEmpty:                 "Its record holds no message yet. Its terminal shows what it does.",
	workerlog.ReasonNotReported: "Sheepdog does not know yet which conversation this agent has open. Read it in its terminal.",
	workerlog.ReasonUnsupported: "Sheepdog cannot read this kind of agent's record. Read it in its terminal.",
	workerlog.ReasonNotFound:    "This agent's record was not found on the computer. Read it in its terminal.",
	workerlog.ReasonUnreadable:  "This agent's record could not be read. Read it in its terminal.",
}

func noMessage(reason string) error {
	why, ok := messageWhy[reason]
	if !ok {
		why = messageWhy[workerlog.ReasonUnreadable]
	}
	return &ReasonError{Reason: reason, Err: errors.New(why)}
}

// LastMessage reads the end of the agent's own record now; its secrets are
// masked.
func (s *Supervisor) LastMessage(ctx context.Context, paneID string) (LastMessage, error) {
	row, ok := s.store.Get(paneID)
	if !ok {
		return LastMessage{}, noMessage(reasonNoAgent)
	}
	if hc.IsRemote(paneID) {
		return LastMessage{}, noMessage(reasonRemote)
	}
	m, err := s.cfg.WorkerLog.LastMessage(workerSessionWithRoots(row, s.paneRoots(ctx, row)))
	s.syncDiscoveredSession(paneID)
	if err != nil {
		return LastMessage{}, noMessage(workerlog.Reason(err))
	}
	if m.Text == "" {
		return LastMessage{}, noMessage(reasonEmpty)
	}
	return LastMessage{Text: s.cfg.Redactor.String(m.Text), Cut: m.Cut}, nil
}
