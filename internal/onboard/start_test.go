package onboard

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/daemon"
)

var updateFixture = flag.Bool("update", false, "rewrite web/setup/start.fixture.json")

const webSetup = "../../web/setup/"

// The page's node tests read the same table the daemon serves; this keeps
// the fixture honest (go test ./internal/onboard -run Fixture -update).
func TestStartFixtureMatchesServedTable(t *testing.T) {
	want, err := json.MarshalIndent(Start(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	path := filepath.Join(webSetup, "start.fixture.json")
	if *updateFixture {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is out of date: run go test ./internal/onboard -run Fixture -update", path)
	}
}

// The same golden summaries are checked by web/setup/start.test.mjs.
func TestSummaryCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(webSetup, "summary.cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Voice, VoiceModel, Preset, OrchModel, OtherName, Want string
	}
	var raw []map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	for _, r := range raw {
		cases = append(cases, struct{ Voice, VoiceModel, Preset, OrchModel, OtherName, Want string }{r["voice"], r["voice_model"], r["preset"], r["orch_model"], r["other_name"], r["want"]})
	}
	for _, c := range cases {
		var p *Preset
		if pr, ok := PresetByID(Presets(), c.Preset); ok {
			p = &pr
		}
		got := Summary(SummaryInput{Voice: c.Voice, VoiceModel: c.VoiceModel, Preset: p, OrchModel: c.OrchModel, OtherName: c.OtherName})
		if got != c.Want {
			t.Errorf("%s/%s:\n got %q\nwant %q", c.Voice, c.Preset, got, c.Want)
		}
	}
}

// No voice comes first and needs no key; the free card is called a trial; DeepSeek and Claude follow
// as equals, with the same kind of facts; every card stays short; and only a
// model we measured carries a cost per question (docs/models.md).
// The page's dataUse (web/setup/start.test.mjs) says the same.
func TestDataUse(t *testing.T) {
	cards := StartCards()[1:] // without "no voice"
	for _, c := range [][3]string{
		{VoiceGemini, "gemini", cards[0].Use}, {VoiceOpenAI, "gemini", cards[0].Use}, {VoiceGemini, "deepseek", cards[1].Use}, {VoiceGemini, "ollama", cards[2].Use},
		{VoiceOpenAI, "deepseek", "DeepSeek may train on what it reads, unless you opt out by email."}, {VoiceOpenAI, "anthropic", ""},
	} {
		if got := DataUse(c[0], c[1]); got != c[2] {
			t.Errorf("voice %s, orchestrator %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestCardWords(t *testing.T) {
	cards := StartCards()
	if c := cards[0]; c.ID != CardNone || c.Need != "" || c.Use != "" || c.Price != "no key" {
		t.Errorf("first card = %+v, want the one that needs no key", c)
	}
	cards = cards[1:]
	if cards[0].ID != CardFree || cards[0].Label != "Free trial" || !strings.Contains(cards[0].Note, "not for daily or confidential work") {
		t.Errorf("first card with a voice = %+v", cards[0])
	}
	facts := regexp.MustCompile(`^For daily use\. \w+ \$\d per 100 questions\. Company in [\w ]+\.$`)
	for i, id := range []string{CardRecommended, CardOpus} {
		c := cards[i+1]
		if c.ID != id || !facts.MatchString(c.Note) || strings.Contains(c.Label, "Recommended") {
			t.Errorf("card %d = %+v, want %s, with the same kind of facts as the other", i+1, c, id)
		}
	}
	measured := map[string]bool{"deepseek-flash": true, "claude-sonnet-5-6": true}
	notes := map[string]string{}
	for _, c := range StartCards() {
		notes["card "+c.ID] = c.Orch + "|" + c.Note
		notes["choice "+c.ID] = c.Orch + "|" + c.Short + " " + c.Price
		if c.Need != "" && !strings.Contains(strings.ToLower(c.Note), c.Price) {
			t.Errorf("card %s: the page says %q, the terminal %q", c.ID, c.Price, c.Note)
		}
		if n := len(strings.Fields(c.Note)); n > 15 || len(strings.Fields(c.Need)) > 6 {
			t.Errorf("card %s is too long for a phone (%d words): %s %s", c.ID, n, c.Note, c.Need)
		}
	}
	for _, p := range Presets() {
		notes["preset "+p.ID] = p.ID + "|" + p.Note
	}
	quality := regexp.MustCompile(`(?i)%|\d of \d|\d s\b|understood|\bfast|replies in|better|best|lowest|most recommended`)
	for name, v := range notes {
		id, note, _ := strings.Cut(v, "|")
		p, _ := PresetByID(Presets(), id)
		if hit := quality.FindString(note); hit != "" {
			t.Errorf("%s says %q; test results belong in docs/models.md: %s", name, hit, note)
		}
		if strings.Contains(note, "per 100 questions") && !measured[p.DefaultModel] {
			t.Errorf("%s gives a cost for %q, which we have not measured: %s", name, p.DefaultModel, note)
		}
	}
}

func TestCardsAndInitialChoice(t *testing.T) {
	ids := []string{}
	for _, c := range StartCards() {
		ids = append(ids, c.ID)
	}
	if len(ids) != 5 || ids[0] != "none" || ids[4] != "custom" {
		t.Errorf("cards = %v", ids)
	}
	for _, tc := range []struct{ v, o, want string }{
		{"gemini", "deepseek", "recommended"}, {"gemini", "anthropic", "opus"}, {"gemini", "gemini", "free"},
		{"none", "gemini", "none"}, {"openai", "anthropic", "custom"}, {"vertex", "vertex", "custom"}, {"gemini", "ollama", "custom"},
	} {
		if got := CardFor(tc.v, tc.o, ""); got != tc.want {
			t.Errorf("CardFor(%s,%s) = %s, want %s", tc.v, tc.o, got, tc.want)
		}
	}
	// The config's defaults; Enter must not lead to a paid key.
	def := config.Default()
	if c := InitialChoice(def.Voice.Provider, def.Brain.Provider, def.Brain.Model); c.Card != "free" || c.Orch != "gemini" {
		t.Errorf("fresh = %+v", c)
	}
	if c := InitialChoice("gemini", "deepseek", ""); c.Card != "recommended" || c.Orch != "deepseek" {
		t.Errorf("saved = %+v", c)
	}
	// A card about one model is not selected over another.
	for model, want := range map[string]string{brain.DefaultAnthropicModel: "opus", "claude-opus-5-5": "custom"} {
		if c := InitialChoice("gemini", "anthropic", model); c.Card != want {
			t.Errorf("saved %s: card %s, want %s", model, c.Card, want)
		}
	}
	if c, ok := CardByID("cost"); !ok || c.ID != "recommended" {
		t.Errorf("the old cost card = %+v, %v", c, ok)
	}
}

// Only a computer where nothing was chosen and no key is found starts without a
// voice. Everyone else keeps what they have after an update: the files here are
// what 0.2.26 saved.
func TestNewInstall(t *testing.T) {
	for name, tc := range map[string]struct {
		env, toml string
		shell     string // a variable only in the environment
		last      string // the last daemon's record, FILE its env file
		lastEnv   string
		want      bool
	}{
		"nothing":                        {want: true},
		"0.2.26's init config, no key":   {toml: config.Template(), want: true},
		"other settings":                 {env: "SHEEPDOG_COMPUTER_NAME=test\nSHEEPDOG_WEB_BIND=0.0.0.0\n", toml: "[web]\nport = 7788\n", want: true},
		"free trial":                     {env: "GEMINI_API_KEY=k\nSHEEPDOG_BRAIN_PROVIDER=gemini\nSHEEPDOG_GEMINI_BACKEND=aistudio\nSHEEPDOG_VOICE_PROVIDER=gemini\n"},
		"a key only in the env file":     {env: "GEMINI_API_KEY=k\n"},
		"a numbered key":                 {env: "GEMINI_API_KEY_2=k\n"},
		"a key only in the environment":  {shell: "GEMINI_API_KEY"},
		"OpenAI only in the environment": {shell: "OPENAI_API_KEY"},
		"Vertex only in the environment": {shell: "VERTEX_API_KEY"},
		"a key in config.toml":           {toml: "[gemini]\napi_key = \"k\"\n"},
		"a choice whose key is gone":     {env: "SHEEPDOG_VOICE_PROVIDER=openai\n"},
		"Vertex without a key":           {env: "SHEEPDOG_GEMINI_BACKEND=vertex\n"},
		"an orchestrator in config.toml": {toml: "[brain]\nprovider = \"deepseek\"\n"},
		"no voice chosen":                {env: "SHEEPDOG_VOICE_ENABLED=false\n"},

		// The last daemon read another env file than the one here.
		"it had keys":                 {last: `{"path":"FILE","had_keys":true}`, lastEnv: "SHEEPDOG_WEB_PORT=7788\n"},
		"it had none, a choice is in": {last: `{"path":"FILE"}`, lastEnv: "SHEEPDOG_BRAIN_PROVIDER=deepseek\n"},
		"a key was put in since":      {last: `{"path":"FILE"}`, lastEnv: "GEMINI_API_KEY=k\n"},
		"nothing in it":               {last: `{"path":"FILE"}`, lastEnv: "SHEEPDOG_WEB_PORT=7788\n", want: true},
		"the record is damaged":       {last: "{"},
		"its file cannot be read":     {last: `{"path":"DIR"}`},
	} {
		t.Run(name, func(t *testing.T) {
			for _, kv := range os.Environ() { // this computer's own keys and choices decide nothing
				if k, _, _ := strings.Cut(kv, "="); strings.Contains(k, "API_KEY") || strings.HasPrefix(k, "SHEEPDOG_") {
					t.Setenv(k, "")
					_ = os.Unsetenv(k)
				}
			}
			dir := t.TempDir()
			cfgPath, envPath := filepath.Join(dir, "config.toml"), filepath.Join(dir, ".env")
			for path, text := range map[string]string{cfgPath: tc.toml, envPath: tc.env} {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.shell != "" {
				t.Setenv(tc.shell, "k")
			}
			t.Setenv("SHEEPDOG_DATA_DIR", dir)
			if tc.last != "" {
				lastEnv := filepath.Join(dir, "project.env")
				record := strings.NewReplacer("FILE", lastEnv, "DIR", dir).Replace(tc.last)
				for path, text := range map[string]string{lastEnv: tc.lastEnv, daemon.EnvRecordFile(dir): record} {
					if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			cfg, err := config.Load(cfgPath)
			if err != nil {
				t.Fatal(err)
			}
			if !cfg.Voice.Enabled {
				t.Error("the voice is off without that choice")
			}
			saved, err := ReadEnvFile(envPath)
			if err != nil {
				t.Fatal(err)
			}
			if got := NewInstall(cfg, saved, cfgPath); got != tc.want {
				t.Errorf("new install = %v, want %v", got, tc.want)
			}
		})
	}
}
