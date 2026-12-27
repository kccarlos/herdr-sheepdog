package supervisor

import (
	"context"
	"errors"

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
	q.Mask = s.cfg.Redactor.String
	page, err := s.cfg.WorkerLog.Chat(sess, q)
	if err != nil {
		return workerlog.ChatPage{}, noMessage(workerlog.Reason(err))
	}
	return page, nil
}

// ChatPicture is a picture that the agent's conversation holds or names.
func (s *Supervisor) ChatPicture(ctx context.Context, paneID, ref string) (workerlog.Picture, error) {
	sess, err := s.recordOf(ctx, paneID)
	if err != nil {
		return workerlog.Picture{}, err
	}
	pic, err := s.cfg.WorkerLog.Picture(ctx, sess, ref, s.cfg.Redactor.String)
	if err != nil && !errors.Is(err, workerlog.ErrPictureGone) {
		return workerlog.Picture{}, noMessage(workerlog.Reason(err))
	}
	return pic, err
}
