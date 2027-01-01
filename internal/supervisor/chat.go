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
	return s.chatOf(sess, q)
}

func (s *Supervisor) chatOf(sess workerlog.Session, q workerlog.ChatQuery) (workerlog.ChatPage, error) {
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
	return s.pictureOf(ctx, sess, ref)
}

func (s *Supervisor) pictureOf(ctx context.Context, sess workerlog.Session, ref string) (workerlog.Picture, error) {
	pic, err := s.cfg.WorkerLog.Picture(ctx, sess, ref, s.cfg.Redactor.String)
	if err != nil && !errors.Is(err, workerlog.ErrPictureGone) {
		return workerlog.Picture{}, noMessage(workerlog.Reason(err))
	}
	return pic, err
}

// ChatHit is an agent whose chat has the words, with a line around them.
type ChatHit struct {
	PaneID string `json:"pane_id"`
	Text   string `json:"text"`
}

// SearchChats looks for words (workerlog.SearchWords) in the chats of panes,
// one after the other, until ctx ends. An agent without a chat to show is no
// hit. partial: ctx ended first, or a long record was not read to its start.
// The words and what is found go to nobody but the caller, and into no log.
func (s *Supervisor) SearchChats(ctx context.Context, panes []string, words string) (hits []ChatHit, partial bool) {
	hits = []ChatHit{}
	for _, pane := range panes {
		if ctx.Err() != nil {
			return hits, true
		}
		sess, err := s.recordOf(ctx, pane)
		if err != nil {
			continue
		}
		line, whole, err := s.cfg.WorkerLog.Search(ctx, sess, words, s.cfg.Redactor.String)
		switch {
		case err != nil:
		case line != "":
			hits = append(hits, ChatHit{PaneID: pane, Text: line})
		case !whole:
			partial = true
		}
	}
	return hits, partial || ctx.Err() != nil
}
