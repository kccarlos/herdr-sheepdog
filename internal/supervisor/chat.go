package supervisor

import (
	"context"

	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// Chat is a page of an agent's conversation for the user's own paired screens
// (GET /api/agents/{pane_id}/chat), its secrets masked. As LastMessage: no
// model gets it, and nothing of it is kept or logged.
func (s *Supervisor) Chat(ctx context.Context, paneID string, q workerlog.ChatQuery) (workerlog.ChatPage, error) {
	sess, err := s.recordOf(ctx, paneID)
	if err != nil {
		return workerlog.ChatPage{}, err
	}
	page, err := s.cfg.WorkerLog.Chat(sess, q)
	s.syncDiscoveredSession(paneID)
	if err != nil {
		return workerlog.ChatPage{}, noMessage(workerlog.Reason(err))
	}
	mask := s.cfg.Redactor.String
	for i := range page.Items {
		it := &page.Items[i]
		it.Text = mask(it.Text)
		if it.Tool != nil {
			it.Tool.Title, it.Tool.Input, it.Tool.Output = mask(it.Tool.Title), mask(it.Tool.Input), mask(it.Tool.Output)
		}
	}
	return page, nil
}

// ChatPicture is a picture that the agent's conversation holds or names.
func (s *Supervisor) ChatPicture(ctx context.Context, paneID, ref string) (workerlog.Picture, error) {
	sess, err := s.recordOf(ctx, paneID)
	if err != nil {
		return workerlog.Picture{}, err
	}
	return s.cfg.WorkerLog.Picture(sess, ref)
}
