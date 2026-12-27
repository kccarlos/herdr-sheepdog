package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The chat goes to the person's screen with its secrets masked everywhere,
// and nowhere else: not into the row, not to the model.
func TestChatIsForThePersonOnly(t *testing.T) {
	secret := "hunter2-not-a-real-secret"
	m := braintest.NewModel()
	h := newBrainHarness(t, m, withWorkerLog(t.TempDir()), func(c *Config) { c.Redactor = redact.New(secret) })
	h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	pics := t.TempDir()
	for _, name := range []string{"a.png", "b.png"} {
		if err := os.WriteFile(filepath.Join(pics, name), []byte("a picture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(path, []byte(`{"type":"user","message":{"content":"Use `+secret+`, password=`+pics+`/a.png `+pics+`/b.png"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"MARMALADE `+secret+`"},{"type":"tool_use","id":"a","name":"Bash","input":{"command":"curl `+secret+`\nls"}},{"type":"tool_use","id":"b","name":"Agent","input":{"description":"d","prompt":"`+secret+`"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","content":"got `+secret+`"}]}}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update("w5:p1", func(a *state.Agent) {
		a.SessionSource, a.SessionKind, a.SessionValue = "herdr:claude", herdr.SessionKindPath, path
	}); err != nil {
		t.Fatal(err)
	}
	page, err := h.sup.Chat(context.Background(), "w5:p1", workerlog.ChatQuery{})
	if err != nil || len(page.Items) != 4 {
		t.Fatalf("Chat = %+v, %v", page, err)
	}
	b, _ := json.Marshal(page)
	if n := strings.Count(string(b), redact.Mask); strings.Contains(string(b), secret) || n < 6 {
		t.Errorf("%d masked, the secret is there: %v\n%s", n, strings.Contains(string(b), secret), b)
	}
	row, _ := h.store.Get("w5:p1")
	kept, _ := json.Marshal(row)
	heard, _ := json.Marshal(m.Calls())
	if strings.Contains(string(kept), "MARMALADE") || strings.Contains(string(heard), "MARMALADE") {
		t.Error("the chat is in the row, or went to the model")
	}

	for pane, want := range map[string]string{"w9:p9": reasonNoAgent} {
		_, err := h.sup.Chat(context.Background(), pane, workerlog.ChatQuery{})
		var re *ReasonError
		if !errors.As(err, &re) || re.Reason != want {
			t.Errorf("%s: %v, want %s", pane, err, want)
		}
		if _, err := h.sup.ChatPicture(context.Background(), pane, "x"); err == nil {
			t.Errorf("%s has pictures", pane)
		}
	}
	if _, err := h.sup.ChatPicture(context.Background(), "w5:p1", "x"); !errors.Is(err, workerlog.ErrPictureGone) {
		t.Errorf("a ref of nothing: %v", err)
	}

	// A path that is masked as a secret does not move the pictures after it.
	var shown []workerlog.ChatPicture
	for _, it := range page.Items {
		shown = append(shown, it.Images...)
	}
	if len(shown) != 1 || shown[0].Name != "b.png" {
		t.Fatalf("pictures %+v", shown)
	}
	if pic, err := h.sup.ChatPicture(context.Background(), "w5:p1", shown[0].Ref); err != nil || pic.Path != filepath.Join(pics, "b.png") {
		t.Errorf("b.png opens %q, %v", pic.Path, err)
	}

	// Who may not look at a pane's screen may not read its chat.
	if _, err := h.store.Update("w5:p1", func(a *state.Agent) {
		a.Labels = map[string]string{"sheepdog.project": "proj-notes", "sheepdog.role": "worker"}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sup.Screen(context.Background(), "w5:p1", 5); err == nil {
		t.Fatal("a factory worker's screen shows")
	}
	if _, err := h.sup.Chat(context.Background(), "w5:p1", workerlog.ChatQuery{}); err == nil {
		t.Error("a factory worker's chat shows")
	}
}
