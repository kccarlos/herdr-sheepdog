package web

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// chatWith has agent fake:1 (Grok) whose record holds a picture and names the
// files of folder dir that the answer has as DIR/….
func chatWith(t *testing.T, o harnessOpts, dir, says string) (h *harness, page workerlog.ChatPage, get func(suffix string) (*http.Response, string)) {
	t.Helper()
	h = newHarness(t, o)
	trackWorking(t, h, "fake:1", "auth", "working")
	record := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(record, []byte(fmt.Sprintf(`{"type":"user","content":[{"type":"text","text":"marmalade"},{"type":"image","url":"data:image/png;base64,%s"},{"type":"image","url":"data:image/png;base64,%s"}]}
{"type":"assistant","content":%q}
`, base64.StdEncoding.EncodeToString([]byte(chatPNG)), base64.StdEncoding.EncodeToString([]byte("<svg onload=x>")), strings.ReplaceAll(says, "DIR", dir))), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update("fake:1", func(a *state.Agent) {
		a.Kind, a.SessionSource, a.SessionKind, a.SessionValue = "grok", "herdr:grok", herdr.SessionKindPath, record
	}); err != nil {
		t.Fatal(err)
	}
	ticket := h.pairDevice().ticket
	h.asRemote()
	get = func(suffix string) (*http.Response, string) {
		t.Helper()
		res, err := http.DefaultClient.Do(h.authedRequest("GET", windowPath("fake:1", "chat")+suffix, ticket, nil, nil))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res, strings.ReplaceAll(string(b), `": `, `":`)
	}
	if code, _ := h.do(h.authedRequest("GET", windowPath("fake:1", "chat"), ticket, nil, nil), &page); code != http.StatusOK || len(page.Items) != 2 {
		t.Fatalf("chat = %d %+v", code, page)
	}
	return h, page, get
}

const chatPNG = "\x89PNG\r\n\x1a\nnot much of a picture"

func imageAt(page workerlog.ChatPage, item, n int) string {
	return "/image?ref=" + url.QueryEscape(page.Items[item].Images[n].Ref)
}

// The conversation goes to a paired device and to nobody else; nothing of it is
// logged or cached.
func TestAgentChat(t *testing.T) {
	h, page, get := chatWith(t, harnessOpts{}, "", "Fixed.")
	if !slices.Contains(h.srv.features(), wsproto.FeatureChat) {
		t.Error("the app is not told that there is a chat")
	}
	before := len(h.log.Tail(0))
	res, body := get("")
	if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" || !strings.Contains(body, `"kind":"user"`) {
		t.Errorf("chat = %d, %v, %s", res.StatusCode, res.Header, body)
	}
	if _, body := get("?rev=" + page.Rev + "&from=0"); !strings.Contains(body, `"unchanged":true`) {
		t.Errorf("nothing new = %s", body)
	}
	for _, q := range []string{"?rev=x&from=nine", "?rev=x&before=-1"} {
		if res, body := get(q); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s = %d %s", q, res.StatusCode, body)
		}
	}
	res, body = get(imageAt(page, 0, 0))
	if hd := res.Header; res.StatusCode != http.StatusOK || body != chatPNG || hd.Get("Content-Type") != "image/png" || hd.Get("Cache-Control") != "no-store" || hd.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(hd.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("picture = %d %v %q", res.StatusCode, hd, body)
	}
	if res, body := get(imageAt(page, 0, 1)); res.StatusCode != http.StatusUnsupportedMediaType || !strings.Contains(body, `"reason":"not_image"`) {
		t.Errorf("what only says that it is a picture = %d %s", res.StatusCode, body)
	}
	for _, ev := range h.log.Tail(0)[before:] {
		if strings.Contains(string(ev.Payload), "marmalade") {
			t.Errorf("%s has the chat: %s", ev.Type, ev.Payload)
		}
	}
	for _, suffix := range []string{"", imageAt(page, 0, 0)} {
		if code, _ := h.do(h.authedRequest("GET", windowPath("fake:1", "chat")+suffix, "", nil, nil), nil); code != http.StatusUnauthorized {
			t.Errorf("chat%s without a device = %d", suffix, code)
		}
	}
}

// Without a session the picture's route says why as the chat's does.
func TestAgentChatPictureOfAnUnknownSession(t *testing.T) {
	h, page, get := chatWith(t, harnessOpts{}, "", "Fixed.")
	if _, err := h.store.Update("fake:1", func(a *state.Agent) { a.SessionSource, a.SessionKind, a.SessionValue = "", "", "" }); err != nil {
		t.Fatal(err)
	}
	_, want := get("")
	res, body := get(imageAt(page, 0, 0))
	if res.StatusCode != http.StatusNotFound || body != want || !strings.Contains(body, `"reason":"not_reported"`) {
		t.Errorf("picture = %d %s; the chat says %s", res.StatusCode, body, want)
	}
}

// A picture that the agent names by path opens; what the client asks for by
// path, or what the path became since, does not.
func TestAgentChatPicturesByPath(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.png", "c.png", ".ssh/d.png"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(chatPNG), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	says := "See DIR/a.png, DIR/b.png, DIR/c.png and DIR/.ssh/d.png"
	_, page, get := chatWith(t, harnessOpts{}, dir, says)
	if err := os.Remove(filepath.Join(dir, "b.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "c.png"), []byte("a secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res, body := get(imageAt(page, 1, 0)); res.StatusCode != http.StatusOK || body != chatPNG || res.Header.Get("Content-Type") != "image/png" {
		t.Errorf("a picture by its path = %d %q", res.StatusCode, body)
	}
	refused := func(suffix string, status int, reason string) {
		t.Helper()
		if res, body := get(suffix); res.StatusCode != status || !strings.Contains(body, `"reason":"`+reason+`"`) || strings.Contains(body, dir) || !strings.Contains(body, `."`) {
			t.Errorf("%s = %d %s, want %d %s in a sentence", suffix, res.StatusCode, body, status, reason)
		}
	}
	refused(imageAt(page, 1, 1), http.StatusNotFound, "gone")
	refused(imageAt(page, 1, 2), http.StatusUnsupportedMediaType, "not_image")
	refused(imageAt(page, 1, 3), http.StatusForbidden, "sensitive")
	refused("/image?ref="+url.QueryEscape(filepath.Join(dir, "a.png")), http.StatusNotFound, "gone")
	refused("/image", http.StatusNotFound, "gone")

	// Without file browsing, only the pictures the record itself holds.
	_, page, get = chatWith(t, harnessOpts{filesOff: true}, dir, says)
	refused(imageAt(page, 1, 0), http.StatusForbidden, "files_off")
	if res, _ := get(imageAt(page, 0, 0)); res.StatusCode != http.StatusOK {
		t.Errorf("a picture in the record, file browsing off = %d", res.StatusCode)
	}
}
