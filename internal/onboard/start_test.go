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

// The free card comes first and is called a trial; DeepSeek and Claude follow
// as equals, with the same kind of facts; every card stays short; and only a
// model we measured carries a cost per question (docs/models.md).
// The page's dataUse (web/setup/start.test.mjs) says the same.
func TestDataUse(t *testing.T) {
	cards := StartCards()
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
	if cards[0].ID != CardFree || cards[0].Label != "Free trial" || !strings.Contains(cards[0].Note, "not for daily or confidential work") {
		t.Errorf("first card = %+v", cards[0])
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
	for _, c := range cards {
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
	if len(ids) != 4 || ids[0] != "free" || ids[3] != "custom" {
		t.Errorf("cards = %v", ids)
	}
	for _, tc := range []struct{ v, o, want string }{
		{"gemini", "deepseek", "recommended"}, {"gemini", "anthropic", "opus"}, {"gemini", "gemini", "free"},
		{"openai", "anthropic", "custom"}, {"vertex", "vertex", "custom"}, {"gemini", "ollama", "custom"},
	} {
		if got := CardFor(tc.v, tc.o, ""); got != tc.want {
			t.Errorf("CardFor(%s,%s) = %s, want %s", tc.v, tc.o, got, tc.want)
		}
	}
	// Nothing saved is the config's defaults; Enter must not lead to a paid key.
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
