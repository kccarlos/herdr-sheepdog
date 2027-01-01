package projects

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// The mailbox of a Codex run (design 8.5): its sandbox stops loopback, so its
// command leaves a file. The agent can write anything here, and links too.
const (
	mailDir = "mail"
	mailIn  = "in"
	mailOut = "out"
	// mailMost and mailNames bound one look at a mailbox, and mailOld is when a
	// name that is no mail is cleared away.
	mailMost  = 20
	mailNames = 1000
	mailOld   = time.Minute
)

var reMail = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}\.json$`)

func (e *Engine) makeMail(s StartSpec) error {
	if s.Kind != KindCodex {
		return nil
	}
	for _, d := range []string{mailIn, mailOut} {
		if err := os.MkdirAll(e.path(s.Project, mailDir, s.Run, d), 0o700); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) removeMail(id, run string) { _ = os.RemoveAll(e.path(id, mailDir, run)) }

// readMail looks at the mailboxes of the open Codex runs.
func (e *Engine) readMail() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, en := range e.all {
		if en.p == nil || en.p.Archived {
			continue
		}
		for _, r := range en.p.Runs {
			run := r.ID
			dir := e.path(id, mailDir, r.ID)
			if r.Kind != KindCodex || r.Phase == PhaseClosed || e.mail[dir] {
				continue
			}
			e.mail[dir] = true
			e.spawn(func(ctx context.Context) {
				e.readBox(ctx, id, run, dir)
				e.mu.Lock()
				delete(e.mail, dir)
				e.mu.Unlock()
			})
		}
	}
}

func (e *Engine) readBox(ctx context.Context, id, run, dir string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	in, err := root.OpenFile(mailIn, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return
	}
	names, _ := in.Readdirnames(mailNames)
	_ = in.Close()
	done := 0
	for _, name := range names {
		if !reMail.MatchString(name) {
			// It is being written, or it is no mail and would stand in the way.
			if info, err := root.Lstat(filepath.Join(mailIn, name)); err == nil && e.clock().Sub(info.ModTime()) > mailOld {
				_ = root.RemoveAll(filepath.Join(mailIn, name))
			}
			continue
		}
		if done++; done > mailMost {
			break
		}
		c, err := readMailFile(root, filepath.Join(mailIn, name))
		reply := replyOf(err)
		if err == nil {
			// A mailbox speaks for its own run only, whatever key is in the mail.
			if project, from, ok := e.byKey(c.Key); !ok || project != id || from.ID != run {
				e.logCommand(id, run, c.Verb, CodeBadKey)
				reply = replyOf(errKey())
			} else {
				c.ID = strings.TrimSuffix(name, ".json")
				if reply, err = e.Report(ctx, c); err != nil {
					return // the daemon ends; the file waits
				}
			}
		}
		// The answer comes first: a request without one is asked again.
		if writeMailFile(root, filepath.Join(mailOut, name), reply) == nil {
			_ = root.RemoveAll(filepath.Join(mailIn, name))
		}
	}
}

// readMailFile opens without waiting and without following a link, so that a
// pipe or a link to another file does no harm.
func readMailFile(root *os.Root, name string) (Command, error) {
	bad := refuse(CodeBadInput, "The request could not be read.", "Run the command again.")
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return Command{}, bad
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > MailMaxBytes {
		return Command{}, bad
	}
	b, err := io.ReadAll(io.LimitReader(f, MailMaxBytes+1))
	var c Command
	if err != nil || len(b) > MailMaxBytes || json.Unmarshal(b, &c) != nil {
		return Command{}, bad
	}
	return c, nil
}

func writeMailFile(root *os.Root, name string, reply Reply) error {
	b, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	tmp := name + ".tmp"
	if err := root.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return root.Rename(tmp, name)
}
