package gateway

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/mcp"
)

// An assistant may send the files on the list of its own plan, over one-time links
// (gateway/README.md "Files"). The gateway only passes them on: which link stands for which
// file is known here alone, and everything it says is checked again.

const (
	linkFor  = 15 * time.Minute
	linksIn  = 3 * time.Second // of the ten that the plan's answer has
	fileIn   = 2 * time.Minute
	dayBytes = 200 << 20 // in a day, on this computer
)

// Files is where a file goes. It makes its own checks, as for a person's file.
type Files interface {
	// WantedFiles are the entries of a waiting plan's list that may still be sent.
	WantedFiles(connection, plan string) []Wanted
	// AddPlanFile calls open when nothing speaks against the file, and allowed when it is all here.
	AddPlanFile(connection, plan string, entry int, open func(size int64) (io.ReadCloser, error), allowed func() error) error
}

// Wanted is an entry of a plan's list, by number from 1.
type Wanted struct {
	Entry int
	Name  string
	Bytes int64
}

// sentFiles counts for the daily limit, also over a restart.
type sentFiles struct {
	Since time.Time `json:"since"`
	Bytes int64     `json:"bytes"`
}

// fileLink is what a link stands for. It is kept under the SHA-256 of the link's secret, and in
// memory only: after a restart the assistant sends its plan again for new ones.
type fileLink struct {
	connection, plan string
	entry            int
	made             moment
}

var (
	aSecret = regexp.MustCompile(`^[0-9a-f]{64}$`)
	aNonce  = regexp.MustCompile(`^[0-9a-f-]{36}$`)
)

const howToSend = "You can send these files yourself, each unchanged, one after the other: curl -T <file> <link>. A link works once, for 15 minutes. " +
	"If your sandbox cannot reach it, ask the person to allow the domain %s in your settings (Claude has them), or to add the files to the plan in Sheepdog. For new links, send the same plan again. Do not repeat the links to anyone."

const noLinks = "This gateway gives no links to send the files of the list. Ask the person to add them to the plan in Sheepdog."

// fileLinks asks the gateway for a link for each file that a plan still needs, and says what to do with them.
// None is no error: the person can always add the files, and a gateway from before this knows no links.
func (l *Link) fileLinks(ctx context.Context, connection, plan string) ([]mcp.Upload, string) {
	if l.Files == nil {
		return nil, ""
	}
	want := l.Files.WantedFiles(connection, plan)
	if len(want) == 0 {
		return nil, ""
	}
	sizes := make([]int64, len(want))
	for i, w := range want {
		sizes[i] = w.Bytes
	}
	ctx, cancel := context.WithTimeout(ctx, linksIn)
	defer cancel()
	f, err := l.ask(ctx, "", msg{"do": "files", "sizes": sizes})
	if err != nil || len(f.Links) != len(want) {
		return nil, noLinks
	}
	made, out := map[string]fileLink{}, []mcp.Upload{}
	for i, link := range f.Links {
		secret, ok := strings.CutPrefix(link, "https://"+l.host+"/u/"+l.key.id+"/")
		if !ok || !aSecret.MatchString(secret) {
			return nil, noLinks // the assistant would send the file there
		}
		sum := sha256.Sum256([]byte(secret))
		made[hex.EncodeToString(sum[:])] = fileLink{connection, plan, want[i].Entry, l.now()}
		out = append(out, mcp.Upload{File: want[i].Name, Link: link})
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	maps.DeleteFunc(l.links, func(_ string, o fileLink) bool { return o.plan == plan || l.since(o.made) >= linkFor })
	maps.Copy(l.links, made)
	return out, fmt.Sprintf(howToSend, l.host)
}

func (l *Link) connected(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.ContainsFunc(l.book.Connections, func(c Connection) bool { return c.ID == id })
}

const linkOver = "This link is over. For a new one, send the same plan again."

// file takes the one file the gateway offers, and says how it went in words for the assistant.
func (l *Link) file(ctx context.Context, f frame) (status int, body string) {
	defer func() {
		if v := recover(); v != nil { // must not end the daemon
			l.c.Log.Log("mcp", "mcp.panic", "", msg{"stack": string(debug.Stack())})
			status, body = 422, "Sheepdog could not take the file."
		}
	}()
	l.mu.Lock()
	o, ok := l.links[f.Link]
	delete(l.links, f.Link)
	l.mu.Unlock()
	if !ok || l.since(o.made) >= linkFor || !l.connected(o.connection) {
		return 410, linkOver
	}
	ctx, cancel := context.WithTimeout(ctx, fileIn)
	defer cancel()
	err := l.Files.AddPlanFile(o.connection, o.plan, o.entry,
		func(size int64) (io.ReadCloser, error) { return l.take(ctx, f.Nonce, size) },
		func() error {
			if !l.connected(o.connection) {
				return &factory.Refusal{Code: "not_connected", Why: linkOver}
			}
			return ctx.Err()
		})
	var ref *factory.Refusal
	switch {
	case errors.As(err, &ref):
		return 409, ref.Why
	case err != nil:
		return 422, "The file did not arrive whole within 2 minutes, or could not be saved. For a new link, send the same plan again."
	}
	return 200, "The file is in the plan, and it is the one on the list."
}

// take fetches the offered file, signed with this computer's key. Its errors stay here: they can hold the address.
func (l *Link) take(ctx context.Context, nonce string, size int64) (io.ReadCloser, error) {
	if !aNonce.MatchString(nonce) {
		return nil, errors.New("not an offer of ours")
	}
	if err := l.spend(size); err != nil {
		return nil, err
	}
	sig, err := l.key.sign(strings.Join([]string{"sheepdog-file-1", l.host, l.key.id, nonce}, "\n"))
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+l.host+"/v1/file/"+l.key.id+"/"+nonce, nil)
	if err != nil {
		return nil, err
	}
	b64 := base64.RawURLEncoding.EncodeToString
	r.Header.Set("Sheepdog-Key", b64(l.key.public))
	r.Header.Set("Sheepdog-Signature", b64(sig))
	r.Header.Set("Accept-Encoding", "identity") // the bytes as they are, with their length
	res, err := l.c.HTTP.Do(r)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK || res.ContentLength != size { // then no more than size can be read
		_ = res.Body.Close()
		return nil, errors.New("not the file that was offered")
	}
	return res.Body, nil
}

// spend counts a file for the day before it is fetched, whatever becomes of it.
func (l *Link) spend(size int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now().wall
	day := *cmp.Or(l.book.Sent, &sentFiles{Since: now})
	if age := now.Sub(day.Since); age >= 24*time.Hour || age < -time.Minute { // a clock that was wrong locks nobody out
		day = sentFiles{Since: now}
	}
	if day.Bytes += size; day.Bytes > dayBytes {
		return &factory.Refusal{Code: "too_large", Why: "This computer takes at most 200 MB of files a day from assistants. The person can add the file in Sheepdog."}
	}
	l.book.Sent = &day
	return l.saveLocked()
}
