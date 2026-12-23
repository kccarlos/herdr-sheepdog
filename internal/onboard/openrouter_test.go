package onboard

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
)

// openRouterAPI answers by the end of the path with "status body".
func openRouterAPI(answers map[string]string) Endpoints {
	ep := DefaultEndpoints()
	ep.HTTP = &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		for end, a := range answers {
			if strings.HasSuffix(r.URL.Path, end) {
				status, body, _ := strings.Cut(a, " ")
				code := http.StatusOK
				if status == "402" {
					code = http.StatusPaymentRequired
				}
				return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			}
		}
		return nil, io.ErrUnexpectedEOF
	})}
	return ep
}

const openRouterModels = `200 {"data":[{"id":"deepseek/deepseek-v4.1-flash"},{"id":"nvidia/nemotron-3-ultra-550b-a55b:free"}]}`

func openRouterFree(bought bool) Endpoints {
	key := `200 {"data":{"limit":1,"limit_remaining":1,"is_free_tier":true}}`
	if bought {
		key = `200 {"data":{"limit":1,"limit_remaining":1,"is_free_tier":false}}`
	}
	return openRouterAPI(map[string]string{"/models": openRouterModels, "/key": key})
}

// An account without bought credit is offered the free model, never the
// paid default it cannot use; with credit the default stays.
func TestOpenRouterSuggestionFollowsTheAccount(t *testing.T) {
	for _, tc := range []struct {
		bought bool
		want   string
	}{{false, openRouterFreeModel}, {true, openRouterDefaultModel}} {
		r := FindModels(context.Background(), openRouterFree(tc.bought).HTTP, Presets(), ModelsRequest{Preset: "openrouter"}, "k")
		if r.Suggested != tc.want || (r.Note != "") == tc.bought {
			t.Errorf("bought %v: suggested %q, note %q", tc.bought, r.Suggested, r.Note)
		}
	}
}

// The no-credit warning is about the model in use: none for a free one.
func TestOpenRouterWarningFollowsTheModelInUse(t *testing.T) {
	for model, want := range map[string]Status{"a/b": Warn, "a/b:free": OK, "openrouter/free": OK} {
		cfg := config.Default()
		cfg.Brain.Provider, cfg.Brain.Model = "openrouter", model
		entry := config.OpenAICompat{Name: "openrouter", BaseURL: "https://openrouter.ai/api/v1", Model: "paid/one"}
		rs := CheckCompat(context.Background(), openRouterFree(false), Compat{Name: entry.Name, BaseURL: entry.BaseURL, APIKey: "k", Model: ModelInUse(cfg, entry)}, false)
		if len(rs) != 2 || rs[1].Status != want || strings.Contains(rs[1].Detail, "$") {
			t.Errorf("%s: %+v", model, rs)
		}
	}
}

// Doctor judges the account against the model that runs (brain.model), not
// the entry's own.
func TestDoctorOpenRouterUsesTheModelInUse(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	cfg := config.Default()
	cfg.Herdr.Socket = filepath.Join(t.TempDir(), "none.sock")
	cfg.Herdr.HCSocket = filepath.Join(t.TempDir(), "none-hc.sock")
	cfg.Push.Mode = config.PushModeOff
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Web.Port = l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	cfg.Brain.Provider, cfg.Brain.Model = "openrouter", "a/b:free"
	cfg.Brain.OpenAICompat = []config.OpenAICompat{{Name: "openrouter", BaseURL: "https://openrouter.ai/api/v1", APIKeyEnv: "OPENROUTER_API_KEY", APIKey: "k", Model: "paid/one"}}
	for _, r := range Doctor(context.Background(), cfg, DoctorOptions{Endpoints: openRouterFree(false)}) {
		if r.Name == "openrouter balance" {
			if r.Status != OK {
				t.Errorf("%+v", r)
			}
			return
		}
	}
	t.Error("no openrouter balance line")
}

// A 402 sends the user to where credit is bought, not to the keys page.
func TestOpenRouterBalanceFixNamesTheCreditsPage(t *testing.T) {
	ep := openRouterAPI(map[string]string{"/chat/completions": `402 {"error":{"message":"Insufficient credits"}}`})
	r := ProbeTools(context.Background(), ep, Compat{Name: "openrouter", BaseURL: "https://openrouter.ai/api/v1", APIKey: "k", Model: "a/b"})
	if r.Problem != KeyBalance || !strings.Contains(r.Detail, "OpenRouter says") || !strings.Contains(r.Fix, "openrouter.ai/settings/credits") {
		t.Errorf("%+v", r)
	}
}
