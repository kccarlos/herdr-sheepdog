package workerlog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/sqlitefile"
)

// Grok Build since 2.0 keeps a session in a database:
//
//	<home>/agent-host/sessions/<id>/session.sqlite, meta.json beside it
//
// Table cursorDiskKV has blobs by the hash of what they hold, under
// agentKv:blob:<hash>. meta.json's latestRootBlobIdHex names the root, a
// protobuf message whose 32-byte fields are the hashes of the conversation's
// parts, the messages among them as JSON, in order. (Its shape is what others
// found out: xurl, src/provider/cursor.rs, reads the same store of Cursor's
// command line. Grok's own source for it is not public.)
//
// Here such a session is turned into the lines of a chat_history.jsonl, which
// the rest of the package reads as if they were the file. The lines are held
// only while something reads the session (grokStoreKept).

const grokStoreName = "session.sqlite"

// logFile is a transcript open for reading: a file, or a grokStore's lines.
type logFile struct {
	io.ReaderAt
	io.Closer
	size int64
	info os.FileInfo
	// began changes when the lines no longer go on from what they were, for
	// a transcript whose file does not tell.
	began int64
}

func (r *Reader) openLog(path string) (*logFile, error) {
	if filepath.Base(path) == grokStoreName {
		return r.openGrokStore(path)
	}
	fh, err := openRegular(path)
	if err != nil {
		return nil, missing(ReasonUnreadable, err)
	}
	st, err := fh.Stat()
	if err != nil {
		_ = fh.Close()
		return nil, missing(ReasonUnreadable, err)
	}
	var at io.ReaderAt = fh
	if r.wrap != nil {
		at = r.wrap(fh)
	}
	return &logFile{ReaderAt: at, Closer: fh, size: st.Size(), info: st}, nil
}

// grokStore is what was read from a session's database last. Once nobody
// reads it, only began, size and sum stay: they tell whether what is read later
// goes on from it.
type grokStore struct {
	stamp string // "" when the lines are not held
	lines []byte
	began int64
	size  int
	sum   [sha256.Size]byte
	// said has the lines of each message by its hash.
	said map[string][]byte
	// idle lets go of the lines.
	idle *time.Timer
}

// goesOn tells whether lines start with those that were read last.
func (s grokStore) goesOn(lines []byte) bool {
	return s.began != 0 && len(lines) >= s.size && sha256.Sum256(lines[:s.size]) == s.sum
}

// grokStoreKept is for how long the lines of a session nobody reads stay.
const grokStoreKept = 5 * time.Minute

func (r *Reader) openGrokStore(path string) (*logFile, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, missing(ReasonUnreadable, err)
	}
	r.storeMu.Lock()
	defer r.storeMu.Unlock()
	root, stamp := grokRoot(path)
	was := r.stores[path]
	s := was
	if was.stamp != stamp {
		lines, said, err := grokStoreLines(path, root, was.said)
		if err == nil && len(lines) == 0 && was.size > 0 {
			err = errors.New("the messages are gone")
		}
		switch {
		case err != nil && was.stamp == "":
			return nil, missing(ReasonUnreadable, err)
		case err != nil: // Grok is at work on it: what was there will do until it is done.
		default:
			if !was.goesOn(lines) {
				s.began = time.Now().UnixNano()
			}
			s.stamp, s.lines, s.said, s.size, s.sum = stamp, lines, said, len(lines), sha256.Sum256(lines)
		}
	}
	if s.idle == nil {
		s.idle = time.AfterFunc(grokStoreKept, func() { r.letGoGrokStore(path) })
	} else {
		s.idle.Reset(grokStoreKept)
	}
	r.stores[path] = s
	return &logFile{ReaderAt: bytes.NewReader(s.lines), Closer: io.NopCloser(nil), size: int64(len(s.lines)), info: st, began: s.began}, nil
}

func (r *Reader) letGoGrokStore(path string) {
	r.storeMu.Lock()
	defer r.storeMu.Unlock()
	s := r.stores[path]
	r.stores[path] = grokStore{began: s.began, size: s.size, sum: s.sum}
}

// grokRoot is the root blob's hash, and what changes when the session does.
func grokRoot(path string) (root, stamp string) {
	meta := filepath.Join(filepath.Dir(path), "meta.json")
	for _, p := range []string{path, path + "-wal", meta} {
		if st, err := os.Stat(p); err == nil {
			stamp += strconv.FormatInt(st.Size(), 10) + "@" + strconv.FormatInt(st.ModTime().UnixNano(), 10) + "|"
		}
	}
	var m struct {
		Root string `json:"latestRootBlobIdHex"`
	}
	if b, err := os.ReadFile(meta); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return strings.ToLower(m.Root), stamp + m.Root
}

var blobKey = regexp.MustCompile(`^agentKv:blob:([0-9a-fA-F]{64})$`)

// grokStoreLines turns the messages into lines; was has those of the messages
// turned before.
func grokStoreLines(path, root string, was map[string][]byte) (out []byte, said map[string][]byte, err error) {
	err = sqlitefile.Table(path, "cursorDiskKV", func(rows []sqlitefile.Row) error {
		out, said = nil, map[string][]byte{}
		blobs := map[string]sqlitefile.Row{}
		for _, row := range rows {
			key, err := row.Column(0)
			if err != nil {
				return err
			}
			if m := blobKey.FindSubmatch(key); m != nil {
				blobs[strings.ToLower(string(m[1]))] = row
			}
		}
		if root == "" {
			return nil // nothing said yet
		}
		row, ok := blobs[root]
		if !ok {
			return os.ErrNotExist
		}
		b, err := row.Column(1)
		if err != nil {
			return err
		}
		var messages uint64 // the field that has them
		for _, h := range hashesIn(b) {
			row, ok := blobs[h.id]
			if !ok || messages != 0 && h.field != messages {
				continue
			}
			lines, ok := was[h.id]
			if !ok {
				b, err := row.Column(1)
				if err != nil {
					return err
				}
				m := decode(b)
				if str(m, "role") == "" {
					continue
				}
				lines = grokStoreMessage(m)
			}
			messages, said[h.id] = h.field, lines
			out = append(out, lines...)
		}
		return nil
	})
	return out, said, err
}

type blobRef struct {
	field uint64
	id    string
}

// hashesIn are the 32-byte fields at the top of a protobuf message.
func hashesIn(b []byte) []blobRef {
	varint := func() (v uint64, ok bool) {
		for i := 0; i < len(b) && i < 10; i++ {
			v |= uint64(b[i]&0x7f) << (7 * i)
			if b[i] < 0x80 {
				b = b[i+1:]
				return v, true
			}
		}
		return 0, false
	}
	var out []blobRef
	for len(b) > 0 {
		key, ok := varint()
		if !ok {
			break
		}
		var skip uint64
		switch key & 7 {
		case 0:
			_, ok = varint()
		case 1:
			skip = 8
		case 2:
			if skip, ok = varint(); ok && skip == 32 && len(b) >= 32 {
				out = append(out, blobRef{key >> 3, hex.EncodeToString(b[:32])})
			}
		case 5:
			skip = 4
		default:
			ok = false
		}
		if !ok || skip > uint64(len(b)) {
			break
		}
		b = b[skip:]
	}
	return out
}

// contextTag opens a message in which Grok tells the model about the computer.
var contextTag = regexp.MustCompile(`^\s*<[a-z_]+[\s>]`)

// grokStoreMessage is a message of the database as lines of chat_history.jsonl:
// one for each of its parts, in their order.
func grokStoreMessage(m object) []byte {
	var out []byte
	line := func(o object) {
		if b, err := json.Marshal(o); err == nil {
			out = append(append(out, b...), '\n')
		}
	}
	parts := objects(m["content"])
	if s, ok := m["content"].(string); ok {
		parts = []object{{"type": "text", "text": s}}
	}
	switch str(m, "role") {
	case "user":
		var content []any
		text := ""
		for _, c := range parts {
			switch str(c, "type") {
			case "text":
				text += str(c, "text") + "\n"
				content = append(content, c)
			case "image", "file":
				if url := pictureURL(c); url != "" {
					content = append(content, object{"type": "image", "url": url})
				}
			}
		}
		o := object{"type": "user", "content": content}
		options := sub(m, "providerOptions")
		for _, by := range options {
			if of, _ := by.(object); yes(of, "isSummary") {
				o["synthetic_reason"] = "compaction_meta"
			}
		}
		if o["synthetic_reason"] == nil && contextTag.MatchString(text) && !strings.Contains(text, "<user_query>") {
			o["synthetic_reason"] = "context"
		}
		line(o)
	case "assistant":
		for _, c := range parts {
			switch str(c, "type") {
			case "text":
				line(object{"type": "assistant", "content": str(c, "text")})
			case "reasoning":
				line(object{"type": "reasoning", "summary": []any{object{"text": str(c, "text")}}})
			case "tool-call":
				input := c["args"]
				if input == nil {
					input = c["input"]
				}
				args, ok := input.(string)
				if !ok {
					b, _ := json.Marshal(input)
					args = string(b)
				}
				line(object{"type": "assistant", "content": "", "tool_calls": []any{object{"id": str(c, "toolCallId"), "name": str(c, "toolName"), "arguments": args}}})
			}
		}
	case "tool":
		// Grok 2 says on the message, not on the part, that a tool failed.
		marked := yes(sub(sub(sub(m, "providerOptions"), "cursor"), "highLevelToolCallResult"), "isError")
		for _, c := range parts {
			if str(c, "type") != "tool-result" {
				continue
			}
			result, failed := c["result"], marked || yes(c, "isError")
			if o := sub(c, "output"); result == nil && o != nil {
				result, failed = o["value"], failed || strings.HasPrefix(str(o, "type"), "error")
			}
			var images []any
			text, ok := result.(string)
			for _, key := range []string{"experimental_content", "content"} {
				for _, p := range objects(c[key]) {
					if url := pictureURL(p); url != "" {
						images = append(images, object{"type": "image", "url": url})
					}
				}
			}
			if !ok && result != nil {
				b, _ := json.Marshal(result)
				text = string(b)
			}
			line(object{"type": "tool_result", "tool_call_id": str(c, "toolCallId"), "content": text, "images": images, "failed": failed})
		}
	}
	return out
}

// pictureURL is the picture of a message's part as an address, "" for none.
func pictureURL(c object) string {
	if !slices.Contains([]string{"image", "file", "media"}, str(c, "type")) {
		return ""
	}
	kind := str(c, "mediaType")
	if kind == "" {
		kind = str(c, "mimeType")
	}
	for _, key := range []string{"image", "data", "url"} {
		switch s := str(c, key); {
		case s == "":
		case strings.Contains(s[:min(len(s), 16)], ":") || strings.HasPrefix(s, "/"):
			return s
		case strings.HasPrefix(kind, "image/"):
			return "data:" + kind + ";base64," + s
		}
	}
	return ""
}
