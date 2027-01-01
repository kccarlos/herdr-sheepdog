package workerlog

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The chat (dev/reference/ws-contract.md "Agent window: the chat"): the end
// of a session's transcript as the items a person reads, for the user's own
// screens and no model. No word of it is kept between two calls: an item's id
// and line are its byte offset in the file, and the client says how far it has
// read (Rev) and from where it wants to hear again (From).

const (
	// chatItems is how many items one page has.
	chatItems = 40
	// chatWindow is how much of the end is read first for a page, and
	// chatReach the most when that holds too few items.
	chatWindow = 1 << 20
	chatReach  = 64 << 20
	// chatNews is how much a client that asks for news is behind at most: the
	// bytes that are read again and the items it gets.
	chatNews      = 16 << 20
	chatNewsItems = 400
	// chatFind is how long a session once found is not looked for again.
	chatFind = 5 * time.Second
	// chatLook is how far past an older page the results of its tools are
	// looked for.
	chatLook = 2 << 20
	// chatLine is the longest line read: one can hold several pictures.
	chatLine = 48 << 20
	// chatThought, chatDetail and chatTitle cap, in runes, a thought, a
	// tool's input or output, and its title.
	chatThought = 8000
	chatDetail  = 4000
	chatTitle   = 200
	// chatPictures is how many pictures one item has, and pathsLooked how many
	// of the paths it names are looked for.
	chatPictures = 12
	pathsLooked  = 100
	// pictureMax is the largest file or data taken for a picture.
	pictureMax = 16 << 20
	// picturesAtOnce is how many pictures are read at once: each reads its
	// whole line anew, and an app asks for all of a message's together.
	picturesAtOnce = 2
	// agyLate is how long the whole copy of a step that agy cut short may
	// come after the step.
	agyLate = 30 * time.Second
)

// ChatQuery is one read of a chat. From and Before are lines (ChatItem.Line).
type ChatQuery struct {
	// Rev is the last page's; "" asks for the newest page.
	Rev string
	// From asks for every item from this line on, if anything changed since Rev.
	From *int64
	// Before asks for the page before this line.
	Before *int64
	// Mask hides the secrets of a text; nil hides nothing.
	Mask func(string) string
}

// ChatPage is the answer.
type ChatPage struct {
	Rev   string     `json:"rev"`
	Items []ChatItem `json:"items"`
	// More: there are items before the first.
	More bool `json:"more,omitempty"`
	// From, when there, is the line from which on Items take the place of the
	// client's, instead of the one it asked for: that was too far back.
	From      *int64 `json:"from,omitempty"`
	Unchanged bool   `json:"unchanged,omitempty"`
	// Reset: what the client holds is of another conversation, or the user
	// went back in this one. Items is the newest page.
	Reset bool `json:"reset,omitempty"`
	// ContextUsed is how full the agent's context is now, in percent; nil when
	// what was read does not say. An older page never does.
	ContextUsed *int `json:"context_used,omitempty"`
}

// The kinds of a ChatItem.
const (
	ChatUser      = "user"
	ChatAssistant = "assistant"
	ChatThinking  = "thinking"
	ChatStep      = "tool"
	ChatNotice    = "notice"
)

// ChatItem is one thing said or done.
type ChatItem struct {
	ID     string        `json:"id"`
	Line   int64         `json:"line"`
	Kind   string        `json:"kind"`
	At     string        `json:"at,omitempty"`
	Text   string        `json:"text,omitempty"`
	Cut    bool          `json:"cut,omitempty"`
	Images []ChatPicture `json:"images,omitempty"`
	Tool   *ChatTool     `json:"tool,omitempty"`
}

// ChatPicture names a picture of an item: Ref is what Picture takes.
type ChatPicture struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
}

// The states of a ChatTool.
const (
	ToolRunning = "running"
	ToolDone    = "done"
	ToolFailed  = "failed"
)

// ChatTool is one tool call and its result.
type ChatTool struct {
	Name string `json:"name"`
	// What is run, read, edit, search, web, agent, ask or other.
	What   string `json:"what"`
	Title  string `json:"title"`
	Input  string `json:"input,omitempty"`
	Output string `json:"output,omitempty"`
	State  string `json:"state"`
}

// Picture is a picture a chat names: Data, or the file at Path.
type Picture struct {
	Name string
	Data []byte
	Path string
}

// ErrPictureGone: the ref names no picture of the conversation now.
var ErrPictureGone = errors.New("workerlog: no such picture")

// chatFile is an open transcript.
type chatFile struct {
	*logFile
	r     *Reader
	res   Resolved
	cwd   string
	epoch string
	mask  func(string) string
	// finished is Codex's newer history, which records what each call did as
	// an item of its own.
	finished bool
}

// chatFound is where a session was found.
type chatFound struct {
	res Resolved
	at  time.Time
}

// findChat is Resolve for a client that asks every second or two: it looks at
// the processes at most every chatFind, and then anew, so that another session
// the user opens in the same program is noticed.
func (r *Reader) findChat(sess Session) (Resolved, error) {
	key := strings.Join([]string{sess.Pane, sess.Agent, sess.Value, sess.Cwd}, "\x00")
	now := time.Now()
	r.mu.Lock()
	was, ok := r.chats[key]
	for k, f := range r.chats {
		if now.Sub(f.at) > chatFind {
			delete(r.chats, k)
		}
	}
	r.mu.Unlock()
	if ok && now.Sub(was.at) <= chatFind && fileExists(was.res.Path) {
		return was.res, nil
	}
	sess.Pane = "" // past the cache of the pane's processes
	res, err := r.Resolve(sess)
	if err == nil {
		r.mu.Lock()
		r.chats[key] = chatFound{res, now}
		r.mu.Unlock()
	}
	return res, err
}

func (r *Reader) openChat(sess Session, mask func(string) string) (*chatFile, error) {
	res, err := r.findChat(sess)
	if err != nil {
		return nil, err
	}
	fh, err := r.openLog(res.Path)
	if err != nil {
		return nil, err
	}
	f := &chatFile{logFile: fh, r: r, res: res, cwd: sess.Cwd, mask: mask}
	if mask == nil {
		f.mask = func(s string) string { return s }
	}
	if res.Format == FormatCodex {
		f.finished = codexFinished(io.NewSectionReader(fh, 0, min(f.size, chatWindow)))
	}
	// Grok writes its file anew when it compacts: another inode then.
	h := fnv.New32a()
	var ino uint64
	if sys, ok := fh.info.Sys().(*syscall.Stat_t); ok {
		ino = uint64(sys.Ino) //nolint:unconvert // the type differs by system
	}
	_, _ = fmt.Fprintf(h, "%s|%d|%d", res.Path, ino, fh.began)
	f.epoch = strconv.FormatUint(uint64(h.Sum32()), 36)
	return f, nil
}

// Chat reads a page of sess's chat. No pane's cursor moves.
func (r *Reader) Chat(sess Session, q ChatQuery) (ChatPage, error) {
	f, err := r.openChat(sess, q.Mask)
	if err != nil {
		return ChatPage{}, err
	}
	defer func() { _ = f.Close() }()
	epoch, known, late := parseRev(q.Rev)
	same := epoch == f.epoch && known <= f.size
	switch {
	case q.Before != nil && same && *q.Before >= 0 && *q.Before <= f.size:
		return f.page(*q.Before, known)
	case q.From != nil && same && *q.From >= 0 && *q.From <= known:
		if known == f.size && !late {
			return ChatPage{Rev: q.Rev, Items: []ChatItem{}, Unchanged: true}, nil
		}
		if p, ok, err := f.news(*q.From, known); err != nil || ok {
			return p, err
		}
	case q.Rev != "" && same && known == f.size && !late && q.Before == nil && q.From == nil:
		return ChatPage{Rev: q.Rev, Items: []ChatItem{}, Unchanged: true}, nil
	}
	p, err := f.page(f.size, -1)
	p.Reset = q.Rev != "" && (q.From != nil || q.Before != nil)
	return p, err
}

// parseRev splits "<epoch>.<bytes read>[.late]"; late says that a cut step's
// whole copy may still come.
func parseRev(rev string) (epoch string, known int64, late bool) {
	parts := strings.Split(rev, ".")
	if len(parts) < 2 {
		return "", 0, false
	}
	known, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", 0, false
	}
	return parts[0], known, len(parts) > 2
}

func (f *chatFile) rev(end int64, p *chatParser) string {
	rev := f.epoch + "." + strconv.FormatInt(end, 10)
	if p.late {
		rev += ".late"
	}
	return rev
}

// news is every item from line from on; ok is false when that cannot tell
// the client what changed since known: the user went back to before from, or
// it is too much.
func (f *chatFile) news(from, known int64) (ChatPage, bool, error) {
	var later *int64
	if f.size-from > chatNews {
		// A step that still runs, with a lot after it. What came before the
		// last part of what the client knows stays as it has it.
		at := lineAfter(f, max(from, known-chatNews/2), f.size)
		if at > known || f.size-at > chatNews {
			return ChatPage{}, false, nil
		}
		from, later = at, &at
	}
	if from > 0 {
		var b [1]byte
		if _, err := f.ReadAt(b[:], from-1); err != nil || b[0] != '\n' {
			return ChatPage{}, false, nil
		}
	}
	p := f.parser()
	end, err := f.scan(p, from, f.size)
	if err != nil {
		return ChatPage{}, false, err
	}
	if p.cutAt >= known {
		return ChatPage{}, false, nil
	}
	items := p.done()
	return ChatPage{Rev: f.rev(end, p), Items: items, From: later, ContextUsed: p.context}, len(items) <= chatNewsItems, nil
}

// lineAfter is the first line that starts at or after a byte of a file.
func lineAfter(f io.ReaderAt, at, size int64) int64 {
	if at == 0 {
		return 0
	}
	br := bufio.NewReader(io.NewSectionReader(f, at-1, size-at+1))
	for at--; ; {
		part, err := br.ReadSlice('\n')
		at += int64(len(part))
		if err == nil || !errors.Is(err, bufio.ErrBufferFull) {
			return at
		}
	}
}

// page is the newest page that ends before line end. known is what the
// client has read, or -1 for the newest page of all.
func (f *chatFile) page(end, known int64) (ChatPage, error) {
	for window := int64(chatWindow); ; window *= 4 {
		start := max(0, end-window)
		p := f.parser()
		if known >= 0 && f.res.Format == FormatAgy {
			if err := f.agyFloor(p, end); err != nil {
				return ChatPage{}, err
			}
		}
		read, err := f.scan(p, start, end)
		if err != nil {
			return ChatPage{}, err
		}
		p.foldAgy()
		if len(p.items) < chatItems && start > 0 && window < chatReach {
			continue
		}
		if known >= 0 && p.anyRunning() {
			p.closed = true
			if _, err := f.scan(p, end, min(f.size, end+chatLook)); err != nil {
				return ChatPage{}, err
			}
		}
		items := p.done()
		cut := max(0, len(items)-chatItems)
		for cut > 0 && items[cut-1].Line == items[cut].Line {
			cut--
		}
		out := ChatPage{Rev: f.rev(read, p), Items: items[cut:], More: cut > 0 || start > 0 && len(items) > 0, ContextUsed: p.context}
		if known >= 0 {
			out.ContextUsed = nil
			out.Rev = f.epoch + "." + strconv.FormatInt(known, 10)
		}
		return out, nil
	}
}

// scan feeds the lines of [start, end) to p and returns where the last whole
// line ends.
func (f *chatFile) scan(p *chatParser, start, end int64) (int64, error) {
	align := false
	if start > 0 {
		var b [1]byte
		if _, err := f.ReadAt(b[:], start-1); err != nil {
			return start, missing(ReasonUnreadable, err)
		}
		align = b[0] != '\n'
	}
	n, err := scanLines(io.NewSectionReader(f, start, end-start), align, func(at int64, b []byte) bool {
		p.read(start+at, b)
		return true
	})
	if err != nil {
		return start, missing(ReasonUnreadable, err)
	}
	return start + n, nil
}

// scanLines calls fn with each whole line and its offset until it returns
// false; as scan (parse.go), but the lines may be longer.
func scanLines(rd io.Reader, align bool, fn func(at int64, line []byte) bool) (int64, error) {
	br := bufio.NewReaderSize(rd, 64<<10)
	var consumed, n int64
	var line []byte
	for {
		part, err := br.ReadSlice('\n')
		n += int64(len(part))
		if n <= chatLine {
			line = append(line, part...)
		}
		switch {
		case err == nil:
			at := consumed
			consumed += n
			if !align && n <= chatLine && !fn(at, bytes.TrimSpace(line)) {
				return consumed, nil
			}
			align = false
			line, n = line[:0], 0
		case errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF):
			return consumed, nil
		default:
			return consumed, err
		}
	}
}

// Picture reads the picture that ref names (ChatPicture.Ref). mask is that of
// the ChatQuery the ref came from: a ref counts the paths of the masked text.
// It waits while picturesAtOnce others are read, until ctx ends.
func (r *Reader) Picture(ctx context.Context, sess Session, ref string, mask func(string) string) (Picture, error) {
	parts := strings.Split(ref, ".")
	if len(parts) != 3 {
		return Picture{}, ErrPictureGone
	}
	line, err1 := strconv.ParseInt(parts[1], 10, 64)
	n, err2 := strconv.Atoi(parts[2])
	select {
	case r.pictures <- struct{}{}:
		defer func() { <-r.pictures }()
	case <-ctx.Done():
		return Picture{}, ctx.Err()
	}
	f, err := r.openChat(sess, mask)
	if err != nil {
		return Picture{}, err
	}
	defer func() { _ = f.Close() }()
	if err1 != nil || err2 != nil || parts[0] != f.epoch || line < 0 || line >= f.size || n < 0 {
		return Picture{}, ErrPictureGone
	}
	p := f.parser()
	p.keep = true
	_, err = scanLines(io.NewSectionReader(f, line, f.size-line), false, func(_ int64, b []byte) bool {
		p.read(line, b)
		p.foldAgy()
		return false
	})
	if err != nil {
		return Picture{}, missing(ReasonUnreadable, err)
	}
	if n >= len(p.kept) {
		return Picture{}, ErrPictureGone
	}
	return p.kept[n], nil
}

// chatParser folds transcript lines into chat items (chat_formats.go).
type chatParser struct {
	f *chatFile
	// keep holds on to the pictures of the lines read (Picture).
	keep bool
	kept []Picture
	// closed: only the results of tools already read are of interest.
	closed bool
	// Of what came after those: the program spoke, the user wrote, and the
	// program spoke after that.
	spoke, wrote, over bool

	line     int64
	n        int // items of this line
	pictures int // pictures of this line
	at       string

	items []*ChatItem
	calls map[string]*ChatItem
	// brief are the calls that show only while they run (chatFile.finished).
	brief map[*ChatItem]bool

	// cutAt is the last line that took back items from before the first line
	// read, or -1.
	cutAt int64
	late  bool
	// context is the last ChatPage.ContextUsed read.
	context *int

	// agy: the steps kept (foldAgy), the calls that wait for a result, and the
	// first step that a later line took back.
	steps   []agyChatStep
	waiting []*ChatItem
	floor   int
	hasStep bool
}

func (f *chatFile) parser() *chatParser {
	return &chatParser{f: f, calls: map[string]*ChatItem{}, brief: map[*ChatItem]bool{}, cutAt: -1, floor: int(^uint(0) >> 1)}
}

func (p *chatParser) read(line int64, b []byte) {
	if len(b) == 0 || b[0] != '{' {
		return
	}
	p.line, p.n, p.pictures, p.at = line, 0, 0, ""
	switch p.f.res.Format {
	case FormatClaude:
		p.claude(b)
	case FormatCodex:
		p.codex(b)
	case FormatAgy:
		p.agy(b)
	case FormatGrok:
		p.grok(b)
	}
}

// add appends an item of the current line.
func (p *chatParser) add(it ChatItem) *ChatItem {
	it.Line, it.ID, it.At = p.line, strconv.FormatInt(p.line, 10)+"."+strconv.Itoa(p.n), p.at
	p.n++
	item := &it
	switch {
	case !p.closed:
		p.items = append(p.items, item)
	case it.Kind == ChatUser:
		p.wrote = true
	case it.Kind != ChatNotice:
		p.spoke, p.over = true, p.over || p.wrote
	}
	return item
}

// say adds words, if there are any, with the pictures they name.
func (p *chatParser) say(kind, text string, pics []ChatPicture) *ChatItem {
	text = p.f.mask(strings.TrimSpace(text))
	limit := MaxMessage
	switch kind {
	case ChatThinking, ChatNotice:
		limit = chatThought
	default:
		pics = append(pics, p.named(text)...)
	}
	if text == "" && len(pics) == 0 {
		return nil
	}
	if n := len(p.items); kind == ChatNotice && n > 0 && p.items[n-1].Kind == kind && p.items[n-1].Text == text {
		return nil // said once is enough
	}
	short := clipRunes(text, limit)
	return p.add(ChatItem{Kind: kind, Text: short, Cut: len(short) < len(text), Images: pics[:min(len(pics), chatPictures)]})
}

// call adds a tool call that waits for its result under id.
func (p *chatParser) call(id, name string, input any) *ChatItem {
	if p.closed {
		return nil
	}
	item := p.add(ChatItem{Kind: ChatStep, Tool: p.f.describe(name, input)})
	if id != "" {
		p.calls[id] = item
	}
	return item
}

// result ends the call under id.
func (p *chatParser) result(id, output string, failed bool, pics []ChatPicture) {
	if item := p.calls[id]; item != nil {
		p.finish(item, output, failed, pics)
	}
}

func (p *chatParser) finish(item *ChatItem, output string, failed bool, pics []ChatPicture) {
	item.Tool.State = ToolDone
	if failed {
		item.Tool.State = ToolFailed
	}
	item.Tool.Output = middle(p.f.mask(strings.TrimSpace(plain(output))), chatDetail)
	item.Images = append(item.Images, pics...)
	item.Images = item.Images[:min(len(item.Images), chatPictures)]
}

func (p *chatParser) anyRunning() bool {
	p.foldAgy()
	for _, it := range p.items {
		if it.Tool != nil && it.Tool.State == ToolRunning {
			return true
		}
	}
	return false
}

// drop takes back every item from the i-th on: the line just read says that
// the user went back.
func (p *chatParser) drop(i int) { p.items = p.items[:i] }

// done is what was read. A call with no result is over when the program went
// on after the user had written since: it ended before it wrote one. (What the
// user writes while a call runs can stand before its result.)
func (p *chatParser) done() []ChatItem {
	p.foldAgy()
	out := make([]ChatItem, 0, len(p.items))
	spoke, over := p.spoke, p.over
	for i := len(p.items) - 1; i >= 0; i-- {
		it := p.items[i]
		switch it.Kind {
		case ChatUser:
			over = over || spoke
		case ChatNotice:
		default:
			spoke = true
		}
		if over && it.Tool != nil && it.Tool.State == ToolRunning {
			it.Tool.State = ToolDone
		}
	}
	for _, it := range p.items {
		if p.f.finished && p.brief[it] && it.Tool.State != ToolRunning {
			continue
		}
		out = append(out, *it)
	}
	return out
}

// ref counts a picture of this line. Every one counts, shown or not, so that a
// ref means the same picture later.
func (p *chatParser) ref(pic Picture) ChatPicture {
	if p.keep {
		p.kept = append(p.kept, pic)
	}
	ref := ChatPicture{Ref: p.f.epoch + "." + strconv.FormatInt(p.line, 10) + "." + strconv.Itoa(p.pictures), Name: pic.Name}
	p.pictures++
	return ref
}

// data is the picture of a "data:image/png;base64,…" address.
func (p *chatParser) data(url string) []ChatPicture {
	head, body, ok := strings.Cut(url, ",")
	if !ok || !strings.HasPrefix(head, "data:image/") || !strings.HasSuffix(head, ";base64") {
		return nil
	}
	return p.base64(strings.TrimSuffix(strings.TrimPrefix(head, "data:"), ";base64"), body)
}

func (p *chatParser) base64(mediaType, body string) []ChatPicture {
	ext, ok := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/jpg": "jpg", "image/gif": "gif", "image/webp": "webp"}[mediaType]
	if !ok || body == "" || base64.StdEncoding.DecodedLen(len(body)) > pictureMax {
		return nil
	}
	pic := Picture{Name: "picture." + ext}
	if p.keep {
		pic.Data, _ = base64.StdEncoding.DecodeString(body)
	}
	return []ChatPicture{p.ref(pic)}
}

// file is the picture at a path, if there is one now.
func (p *chatParser) file(path string) []ChatPicture {
	path = strings.TrimPrefix(strings.TrimSpace(path), "file://")
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		path = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(path) {
		if p.f.cwd == "" {
			return nil
		}
		path = filepath.Join(p.f.cwd, path)
	}
	path = filepath.Clean(path)
	ref := p.ref(Picture{Name: filepath.Base(path), Path: path})
	if st, err := os.Stat(path); !p.keep && (err != nil || !st.Mode().IsRegular() || st.Size() > pictureMax) {
		return nil
	}
	return []ChatPicture{ref}
}

const pictureExt = `\.(?i:png|jpe?g|gif|webp)`

var (
	// A path in a Markdown picture or link, in backticks or in quotes may have
	// spaces.
	quotedPicture = regexp.MustCompile("\\]\\(<?((?:[^()<>\n]|\\([^()\n]*\\))+" + pictureExt + ")>?(?:\\s+\"[^\"\n]*\")?\\)|`([^`\n]+" + pictureExt + ")`|\"((?:~|file://)?/[^\"\n]+" + pictureExt + ")\"")
	// A bare one is absolute, may follow any mark but not a word or another
	// path ("//" is an address), and ends at a mark, also a Chinese one.
	barePicture = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./~\\-])((?:~|file://)?/[^/\s` + "`" + `()\[\]"'<>|，。；：、！？（）「」『』【】《》][^\s` + "`" + `()\[\]"'<>|，。；：、！？（）「」『』【】《》]*)`)
	pictureEnd  = regexp.MustCompile(pictureExt)
)

// named finds the pictures whose paths text names, each once, in the order
// they stand.
func (p *chatParser) named(text string) []ChatPicture {
	if !pictureEnd.MatchString(text) {
		return nil
	}
	type found struct {
		at   int
		path string
	}
	var all []found
	add := func(at int, path string, coded bool) {
		if coded || strings.HasPrefix(path, "file://") {
			path = unescapePath(path)
		}
		if !strings.Contains(path, "://") || strings.HasPrefix(path, "file://") {
			all = append(all, found{at, path})
		}
	}
	rest := []byte(text)
	for _, m := range quotedPicture.FindAllStringSubmatchIndex(text, -1) {
		switch {
		case m[2] >= 0:
			add(m[0], text[m[2]:m[3]], true)
			for j := m[0]; j < m[1]; j++ {
				rest[j] = ' '
			}
		case m[4] >= 0: // or a command that names it: looked at below too
			add(m[0], text[m[4]:m[5]], false)
		default:
			add(m[0], text[m[6]:m[7]], false)
		}
	}
	for at := 0; at < len(rest); {
		m := barePicture.FindSubmatchIndex(rest[at:])
		if m == nil {
			break
		}
		start, next := at+m[2], at+m[3]
		for _, e := range pictureEnd.FindAllIndex(rest[start:next], -1) {
			if end := start + e[1]; endsName(rest[end:next]) {
				add(start, string(rest[start:end]), false)
				next = end
				break
			}
		}
		at = next
	}
	slices.SortStableFunc(all, func(a, b found) int { return a.at - b.at })
	var out []ChatPicture
	seen := map[string]bool{}
	for _, f := range all {
		if !seen[f.path] && len(seen) < pathsLooked {
			seen[f.path] = true
			out = append(out, p.file(f.path)...)
		}
	}
	return out
}

// endsName reports whether a name can end before rest: "a.png." does,
// "a.png.bak", "a.png_old" and "a.png/b" do not.
func endsName(rest []byte) bool {
	rest = bytes.TrimLeft(rest, ".")
	return len(rest) == 0 || !isWordByte(rest[0]) && rest[0] != '/'
}

func isWordByte(c byte) bool {
	return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func unescapePath(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(n))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

var terminalCodes = regexp.MustCompile("\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|[@-Z\\\\-_])|[\x00-\x08\x0b\x0c\x0e-\x1f]")

// plain is what a program printed, without a terminal's codes.
func plain(s string) string {
	return terminalCodes.ReplaceAllString(strings.ReplaceAll(s, "\r\n", "\n"), "")
}

// middle keeps both ends of a long text and says how much it left out.
func middle(s string, most int) string {
	r := []rune(s)
	if len(r) <= most {
		return s
	}
	half := most/2 - 20
	return string(r[:half]) + fmt.Sprintf("\n… %d characters left out …\n", len(r)-2*half) + string(r[len(r)-half:])
}

// chatTime is a line's time as the API writes it, "" for none.
func chatTime(v any) string {
	s, _ := v.(string)
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
