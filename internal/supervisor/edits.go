package supervisor

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/edit"
	"github.com/kccarlos/herdr-sheepdog/internal/hc"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/prose"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The change a question is about (internal/edit; dev/reference/ws-contract.md
// "The edit"). Two edits of one file are asked for in the same words, so the
// words do not tell which question it is: the change does (sameQuestion). A new
// one has a new id, so whatever still holds the old one, an old app, a button on
// a notification, a word said or a page, answers nothing.

// EditSeenUnknown is the edit_seen of an answer whose card said that it cannot
// show the change.
const EditSeenUnknown = "unknown"

// editReadFor is how long a change is read before it counts as unknown, and
// editReadEvery how often it is tried: the agent writes its record a moment
// before it asks.
const (
	editReadFor   = time.Second
	editReadEvery = 50 * time.Millisecond
)

// editSecretName is the file of editSecretIn, in the data folder.
const editSecretName = "edit.key"

var (
	// ErrEditChanged: the change is not the one the user saw, or cannot be read
	// now. Nothing was sent.
	ErrEditChanged = errors.New("the change is not the one the user saw")
	// ErrEditReading: the change is still being read. Nothing was sent.
	ErrEditReading = errors.New("the change is still being read")
)

// EditSeen is what the client says it showed of the change; the zero value: it
// does not know the feature.
type EditSeen struct {
	Hash    string
	Unknown bool
}

type editSeenKey struct{}

// WithEditSeen gives the answers made with ctx what the client showed.
func WithEditSeen(ctx context.Context, seen EditSeen) context.Context {
	return context.WithValue(ctx, editSeenKey{}, seen)
}

// editSecretIn is the secret that keys the names of changes. It is kept in dir, so
// that a question's change is known again after a restart (state.PendingAction's
// EditKey). Without the file it is a new one, and every open edit a new question.
func editSecretIn(dir string) []byte {
	fresh := make([]byte, 32)
	_, _ = rand.Read(fresh) // never fails
	if dir == "" {
		return fresh
	}
	path := filepath.Join(dir, editSecretName)
	if f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0); err == nil {
		defer func() { _ = f.Close() }()
		st, err := f.Stat()
		kept := make([]byte, len(fresh))
		if err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o077 == 0 && st.Size() == int64(len(kept)) {
			if _, err := io.ReadFull(f, kept); err == nil {
				return kept
			}
		}
	}
	tmp, err := os.CreateTemp(dir, editSecretName+".*") // mode 0600
	if err != nil {
		return fresh
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(fresh)
	if closed := tmp.Close(); err == nil && closed == nil {
		_ = os.Rename(tmp.Name(), path)
	}
	return fresh
}

// editReader reads the changes of row's agent.
func (s *Supervisor) editReader(row state.Agent) edit.Reader {
	return edit.Reader{Dir: hc.LocalCwd(row.PaneID, row.Cwd), Private: []string{s.cfg.DataDir}, Mask: s.cfg.Redactor.String, Secret: s.editSecret}
}

// readEdit is the change that ask, on row's screen, is about: the one waiting
// call of the agent's own record that fits it, or, where there is no record to
// read, the box on the screen. Call it without s.mu: it reads files.
func (s *Supervisor) readEdit(ctx context.Context, row state.Agent, ask edit.Ask) *edit.Change {
	r := s.editReader(row)
	if ask.File == "" {
		return edit.None()
	}
	if hc.IsRemote(row.PaneID) {
		return r.OnScreen(ask)
	}
	calls, err := s.cfg.WorkerLog.WaitingEdits(workerSessionWithRoots(row, s.paneRoots(ctx, row)))
	switch {
	case err == nil:
		return r.Find(ask, calls)
	case workerlog.Reason(err) == workerlog.ReasonUnreadable:
		return edit.Missed()
	}
	return r.OnScreen(ask)
}

// editSig puts the change into a question's signature (promptSignature).
func editSig(words string, c *edit.Change) string {
	if c == nil || c.Key == "" {
		return words
	}
	return words + "\x02" + c.Key
}

// sameSig reports whether now, just read, is the prompt was: the same words, and
// not another change that is known.
func sameSig(was, now string) bool {
	w, wasKey, _ := strings.Cut(was, "\x02")
	n, nowKey, _ := strings.Cut(now, "\x02")
	return w == n && (nowKey == "" || nowKey == wasKey)
}

func sameWords(a, b string) bool {
	a, _, _ = strings.Cut(a, "\x02")
	b, _, _ = strings.Cut(b, "\x02")
	return a == b
}

// sameQuestion reports whether the open question p is what now asks: the same
// words, and the same change.
//
// A change that was known has to be found again, also after a restart (EditKey):
// one that cannot be told any more may be another one, and is a question of its
// own. While p's first change is being read, the first one that is read is p's,
// unless the agent wrote it after p was seen. Once the user was told that it
// cannot be shown, any that is known is another, and so is one that cannot be
// seen either as soon as a call that p may be (EditWaits) waits no more. A record
// that cannot be read at this moment decides nothing here (editHolds).
func (s *Supervisor) sameQuestion(p state.PendingAction, now herdr.Prompt) bool {
	if s.promptSignature(now) != pendingSignature(p) {
		return false
	}
	c := now.Change
	switch {
	case c == nil || c.Missed:
		return true
	case p.EditKey != "":
		return c.Key == p.EditKey
	case p.Edit != nil && p.Edit.View.State == edit.Reading:
		return c.Key == "" || !c.At.After(p.CreatedAt)
	case c.Key != "":
		return false
	}
	return !slices.ContainsFunc(p.EditWaits, func(k string) bool { return !slices.Contains(c.Waits, k) })
}

// editHolds reports whether p's change was seen to be the waiting one just now,
// which every answer needs: what was known before proves nothing. Of one that the
// user was told cannot be seen there is nothing to check.
func editHolds(p state.PendingAction, now *edit.Change) bool {
	switch {
	case p.Edit == nil:
		return now == nil
	case p.EditKey != "":
		return now != nil && !now.Missed && now.Key == p.EditKey
	}
	return p.Edit.View.State != edit.Reading && (now == nil || now.Key == "")
}

// startEditLocked gives the new question p its change, and reads on for a moment
// when it was not in the agent's record yet. Caller holds s.mu and stores p.
func (s *Supervisor) startEditLocked(p *state.PendingAction, prompt herdr.Prompt) {
	if prompt.Edit == nil {
		return
	}
	p.Edit, p.EditFile = prompt.Change, prompt.Edit.File
	if p.Edit == nil {
		p.Edit = edit.None()
	}
	p.EditKey, p.EditWaits = p.Edit.Key, p.Edit.Waits
	if p.Edit.Key == "" && p.Edit.Retry && !s.shut {
		s.readEditLocked(p)
	}
}

// readEditLocked begins to read the change of p. Caller holds s.mu and stores p.
func (s *Supervisor) readEditLocked(p *state.PendingAction) {
	p.Edit = &edit.Change{View: edit.View{State: edit.Reading}}
	if s.editReads == nil {
		s.editReads = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	s.editReads[p.ID] = done
	s.replies.Add(1)
	go func(id, pane string) {
		defer s.replies.Done()
		defer func() {
			s.mu.Lock()
			delete(s.editReads, id)
			s.mu.Unlock()
			close(done)
		}()
		s.readOn(id, pane)
	}(p.ID, p.PaneID)
}

// readOn looks for the change of the open question id until it is there, the
// question is gone, or its time is over, also in the middle of a read.
func (s *Supervisor) readOn(id, pane string) {
	ctx, cancel := context.WithTimeout(s.life, s.editReadFor)
	defer cancel()
	screens := make(chan *paneScreen)
	go func() {
		every := time.NewTicker(editReadEvery)
		defer every.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-every.C:
			}
			screen := s.readScreen(ctx, pane)
			select {
			case <-ctx.Done():
				return
			case screens <- screen:
			}
		}
	}()
	var last herdr.Prompt
	for {
		select {
		case <-ctx.Done():
			if s.life.Err() == nil {
				s.readOver(id, last)
			}
			return
		case screen := <-screens:
			if screen.err == nil && screen.asks {
				last = screen.prompt
			}
			if !s.stillReads(id, screen) {
				return
			}
		}
	}
}

// stillReads takes the change on screen, if it is there, and reports whether that
// of the question id is still to be read.
func (s *Supervisor) stillReads(id string, screen *paneScreen) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	reads := func(p state.PendingAction, open bool) bool {
		return open && p.Edit != nil && p.Edit.View.State == edit.Reading
	}
	p, _, open := s.questionByID(id)
	if reads(p, open) && screen.err == nil && screen.asks && s.sameQuestion(p, screen.prompt) {
		s.takeEditLocked(p, screen.prompt)
		p, _, open = s.questionByID(id)
	}
	return reads(p, open)
}

// readOver ends the reading of the question id: its change is unknown. One that
// was known, before a restart, may be another one now: last, the prompt that was
// read last, is then a question of its own.
func (s *Supervisor) readOver(id string, last herdr.Prompt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, slot, open := s.questionByID(id)
	if !open || p.Edit == nil || p.Edit.View.State != edit.Reading {
		return
	}
	if p.EditKey == "" {
		c := edit.None()
		if last.Change != nil {
			c.Waits = last.Change.Waits
		}
		s.setEditLocked(p, slot, c)
		return
	}
	s.promptGoneLocked(p, slot)
	if row, ok := s.store.Get(p.PaneID); ok && last.Edit != nil {
		s.raiseAnotherLocked(row, last)
	}
}

// editRead waits until the change of question id was read, or cannot be, and
// gives the question as it is then. Call it without s.mu.
func (s *Supervisor) editRead(ctx context.Context, p state.PendingAction) state.PendingAction {
	s.mu.Lock()
	done := s.editReads[p.ID]
	s.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
		}
	}
	if now, _, ok := s.questionByID(p.ID); ok {
		return now
	}
	return p
}

// takeEditLocked takes what now shows of p's change into the open question p.
// now is p's own question (sameQuestion). Caller holds s.mu.
func (s *Supervisor) takeEditLocked(p state.PendingAction, now herdr.Prompt) {
	cur, slot, ok := s.questionByID(p.ID)
	c := now.Change
	if !ok || now.Edit == nil || c == nil {
		return
	}
	switch {
	case cur.Edit == nil: // after a restart
		if c.Missed && cur.EditKey != "" && !s.shut {
			s.readEditLocked(&cur)
			c = cur.Edit
		}
	case c.Missed, cur.Edit.View.State == edit.Reading && c.Key == "", cur.Edit.Same(c):
		return
	}
	cur.EditFile = now.Edit.File
	s.setEditLocked(cur, slot, c)
}

// setEditLocked makes c the change of the open question p. Caller holds s.mu.
func (s *Supervisor) setEditLocked(p state.PendingAction, slot bool, c *edit.Change) {
	switch p.Edit = c; {
	case c.Key != "":
		p.EditKey, p.EditWaits = c.Key, nil
	case len(c.Waits) > 0:
		p.EditWaits = c.Waits
	}
	p.SpokenSummary = s.editSummary(p, s.sayOf(p.PaneID), s.ceoChineseLocked())
	if sameWords(s.lastPrompt[p.PaneID], pendingSignature(p)) {
		s.lastPrompt[p.PaneID] = editSig(pendingSignature(p), c)
	}
	if n := s.editNotes[p.PaneID]; n.last == p.ID {
		n.key = p.EditKey
		s.editNotes[p.PaneID] = n
	}
	s.updateQuestionLocked(p, slot)
	s.invalidateBriefingLocked()
	s.log.Log(logSource, "pending.edit", p.PaneID, editLogged(p))
}

// editLogged is what the log, and so every client's events, has of p's change:
// counts, never a line or a path.
func editLogged(p state.PendingAction) map[string]any {
	v := p.Edit.View
	return map[string]any{"id": p.ID, "state": v.State, "added": v.Added, "deleted": v.Deleted, "files": len(v.Files), "source": v.Source}
}

// editSummary is the sentence about p, a question about a change: what it is
// called and how much it is, or that the user has to look where something is hidden.
func (s *Supervisor) editSummary(p state.PendingAction, alias string, zh bool) string {
	name, added := p.EditFile, false
	v := p.Edit.View
	if len(v.Files) > 0 {
		name, added = path.Base(v.Files[0].Path), v.Files[0].Status == "added"
	}
	line := ""
	switch {
	case zh && name == "":
		line = alias + " 想修改文件"
	case zh && added:
		line = alias + " 想新建 " + name
	case zh:
		line = alias + " 想修改 " + name
	case name == "":
		line = alias + " wants to edit a file"
	case added:
		line = alias + " wants to create " + name
	default:
		line = alias + " wants to edit " + name
	}
	switch {
	case v.State == edit.Reading, v.State == edit.Unknown:
	case p.Edit.Unseen() && zh:
		return s.cfg.Redactor.String(line + "。请打开看过再回答。")
	case p.Edit.Unseen():
		return s.cfg.Redactor.String(line + ". Open it to answer.")
	default:
		if v.Added > 0 {
			line += pickLang(zh, fmt.Sprintf(", %d added", v.Added), fmt.Sprintf("，增加 %d 行", v.Added))
		}
		if v.Deleted > 0 {
			line += pickLang(zh, fmt.Sprintf(", %d removed", v.Deleted), fmt.Sprintf("，删除 %d 行", v.Deleted))
		}
	}
	return s.cfg.Redactor.String(prose.Spoken(line+pickLang(zh, ".", "。"), 0))
}

// editAnswer is why an answer to p must not be sent, now being the change that
// waits at this moment, and was p's before it was read: nil when it may.
func editAnswer(ctx context.Context, p state.PendingAction, was, now *edit.Change) error {
	seen, _ := ctx.Value(editSeenKey{}).(EditSeen)
	if p.Edit == nil {
		if seen.Hash != "" || now != nil {
			return ErrEditChanged
		}
		return nil
	}
	hash := p.Edit.View.Hash
	switch {
	case p.Edit.View.State == edit.Reading:
		return ErrEditReading
	case !editHolds(p, now), was != nil && was.View.Hash != "" && hash == "", seen.Hash != "" && seen.Hash != hash, seen.Unknown && hash != "":
		return ErrEditChanged
	}
	return nil
}

// unseenEdit is why words do not approve p, whose change the user cannot have
// seen; "" when they may.
func (s *Supervisor) unseenEdit(p state.PendingAction) string {
	if !p.Edit.Unseen() {
		return ""
	}
	return fmt.Sprintf("the change %s asks for is not shown whole, so words do not approve it: the user has to open the card and tap it", s.aliasOf(p.PaneID))
}

// raiseAnotherLocked makes the question now, which took the place of another on row's
// blocked pane, a question of its own and tells of it. Caller holds s.mu.
func (s *Supervisor) raiseAnotherLocked(row state.Agent, now herdr.Prompt) bool {
	sig := editSig(s.promptSignature(now), now.Change)
	prev := s.lastPrompt[row.PaneID]
	if row.State != herdr.StateBlocked || s.shut || prev == sig && now.Edit == nil {
		return false
	}
	s.lastPrompt[row.PaneID] = sig
	s.replies.Add(1)
	go func() { // announcing may run the orchestrator, which may be the caller
		defer s.replies.Done()
		if !s.raiseReprompt(s.life, row, now, "recheck", 0) {
			s.releasePromptClaim(row.PaneID, sig, prev)
		}
	}()
	return true
}

// PendingEdit is the whole change of the open question id (GET
// /api/pending/{id}/edit), ErrPendingGone when there is none.
func (s *Supervisor) PendingEdit(id string) (edit.Full, error) {
	p, _, ok := s.questionByID(id)
	if !ok || p.Edit == nil {
		return edit.Full{}, ErrPendingGone
	}
	return p.Edit.Full(), nil
}

// editNote is the notification of a pane's edits that were asked for in the same
// words: the later one takes the place of the one before.
type editNote struct {
	words, key string // of the change
	first      string // the id of the question it began with
	last       string
}

// anotherEditLocked notes that id is a question about an edit, asked in words,
// and reports whether another one in these words came before it on the pane.
// What was told of that one was not about this one. With the same change, c, it is
// that question again (it was revived). Caller holds s.mu.
func (s *Supervisor) anotherEditLocked(pane, id, words string, c *edit.Change) bool {
	key := ""
	if c != nil {
		key = c.Key
	}
	was, ok := s.editNotes[pane]
	if !ok || was.words != words {
		s.editNotes[pane] = editNote{words: words, key: key, first: id, last: id}
		return false
	}
	s.editNotes[pane] = editNote{words: words, key: key, first: was.first, last: id}
	if key != "" && key == was.key {
		return false
	}
	k := promptKey{pane: pane, sig: words}
	s.untellLocked(k)
	delete(s.told.told, k)
	return true
}

// restoreEditNotes goes on with the edits that were open before a restart.
func (s *Supervisor) restoreEditNotes() {
	s.editNotes = map[string]editNote{}
	for _, q := range s.store.Questions() {
		if q.EditKey != "" {
			s.editNotes[q.PaneID] = editNote{words: pendingSignature(q), key: q.EditKey, first: q.ID, last: q.ID}
		}
	}
}

// editNote is the id under which the phones show p, when that is not its own.
func (s *Supervisor) editNote(p state.PendingAction) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := s.editNotes[p.PaneID]; n.last == p.ID && n.first != p.ID {
		return n.first
	}
	return ""
}
