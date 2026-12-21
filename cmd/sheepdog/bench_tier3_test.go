package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/bench/tier3"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/eval"
)

func TestWantsTier3(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want bool
	}{
		{[]string{"--tier", "3", "--root", "x"}, true},
		{[]string{"--tier=3"}, true},
		{[]string{"-tier", "3"}, true},
		{[]string{"--tier", "2"}, false},
		{nil, false},
		{[]string{"--filter", "3"}, false},
		{[]string{"--", "--tier", "3"}, false},
	} {
		if got := wantsTier3(tt.args); got != tt.want {
			t.Errorf("wantsTier3(%v) = %v", tt.args, got)
		}
	}
}

func TestTier3UsageDocumentsVoice(t *testing.T) {
	var b strings.Builder
	printBenchTier3Usage(&b)
	for _, want := range []string{"--voice", "--tts-model", "--cache-dir", "--say", "--voice-backend", "--voice-model", "--tts-backend", "--brain-provider", "--repeat-start"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("usage lacks %s", want)
		}
	}
}

// AI Studio is the default only when the bench key is set and Vertex is
// not; values are fake.
func TestGoogleBackendDefault(t *testing.T) {
	for _, tc := range []struct{ bench, key, project, want string }{
		{"", "", "", "vertex"},
		{"b", "", "", "aistudio"},
		{"b", "k", "", "aistudio"},
		{"b", "k", "p", "vertex"},
		{"", "k", "p", "vertex"},
	} {
		t.Setenv(benchKeyEnv, tc.bench)
		if got := googleBackendDefault(tc.key, tc.project); got != tc.want {
			t.Errorf("%+v: %q", tc, got)
		}
	}
}

// An aistudio voice runs on the bench key alone, never the user's pool.
func TestBenchVoice(t *testing.T) {
	for _, tc := range []struct {
		bench, backend, model string
		wantErr               bool
		wantKeys              string
	}{
		{"b", "aistudio", "gemini-4-live", false, "b"},
		{"", "aistudio", "", true, ""},
		{"b", "vertex", "", false, "user"},
		{"b", "nope", "", true, ""},
		{"b", "", "", false, "b"}, // the config's aistudio
	} {
		t.Setenv(benchKeyEnv, tc.bench)
		cfg := config.Default()
		cfg.Gemini.APIKeys = []string{"user"}
		err := benchVoice(&cfg, tc.backend, tc.model)
		if (err != nil) != tc.wantErr {
			t.Errorf("%+v: err %v", tc, err)
			continue
		}
		if err == nil && (strings.Join(cfg.Gemini.APIKeys, ",") != tc.wantKeys || (tc.model != "" && cfg.Gemini.Model != tc.model)) {
			t.Errorf("%+v: keys %v model %q", tc, cfg.Gemini.APIKeys, cfg.Gemini.Model)
		}
	}
}

// --tts-backend picks the renderer; an unknown one is refused (no call).
func TestBenchSynthsBackend(t *testing.T) {
	t.Setenv(benchKeyEnv, "b")
	dir := t.TempDir()
	for backend, want := range map[string]string{"aistudio": "gemini/gemini-3.8-flash-tts|say", "vertex": "gemini/gemini-2.5-flash-tts|say"} {
		syn, _, err := benchSynths(backend, "k", "p", dir, "", false, io.Discard)
		if err != nil || syn.ID() != want {
			t.Errorf("%s: %v %v", backend, syn, err)
		}
	}
	if _, _, err := benchSynths("nope", "", "", dir, "", false, io.Discard); err == nil {
		t.Error("unknown backend accepted")
	}
}

// bench rejudge on a tier-3 dir adds segment verdicts, keeps the
// run-level ones, and resumes past runs already judged.
func TestRejudgeTier3Resumes(t *testing.T) {
	const glob = "../../testdata/bench/tier3/smoke.json"
	scs, err := tier3.LoadGlob(glob, "")
	if err != nil || len(scs) == 0 {
		t.Fatal(scs, err)
	}
	dir := t.TempDir()
	rec := tier3.Record{SimRun: eval.SimRun{Scenario: scs[0].ID, Repeat: 3, Status: eval.RunPass, Facts: "f",
		Verdicts:   []eval.NamedVerdict{{Name: "answered", Verdict: eval.Verdict{Answer: eval.AnswerYes}}},
		Transcript: []eval.SimLine{{Who: "ceo", Text: "status?"}, {AtMS: 900, Who: "sheepdog", Text: "All idle."}}}}
	b, _ := json.Marshal([]tier3.Record{rec})
	if err := os.WriteFile(filepath.Join(dir, "tier3.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	j := &eval.FakeJudge{Default: eval.AnswerYes}
	if code := rejudgeTier3(t.Context(), dir, j, "fake-id", glob, "", io.Discard); code != 0 {
		t.Fatalf("exit %d", code)
	}
	calls := len(j.Inputs())
	var got []tier3.Record
	b, _ = os.ReadFile(filepath.Join(dir, "tier3.json"))
	if err := json.Unmarshal(b, &got); err != nil || len(got) != 1 || len(got[0].Segments) != 1 || got[0].SegmentJudge != "fake-id" || len(got[0].Verdicts) != 1 || calls == 0 {
		t.Fatalf("records %+v (%v), %d judge calls", got, err, calls)
	}
	if code := rejudgeTier3(t.Context(), dir, j, "fake-id", glob, "", io.Discard); code != 0 || len(j.Inputs()) != calls {
		t.Fatalf("second pass: exit %d, %d new judge calls", code, len(j.Inputs())-calls)
	}
}

// bench run without --out writes under bench-results/, and that folder must
// stay gitignored: a run folder is megabytes of JSON, and dev/bench/results
// had grown to 819 MB in the tree before the default moved here.
func TestDefaultBenchOutIsGitignored(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 5, 7, 0, time.UTC)
	got := defaultBenchOut("tier2", now)
	if want := filepath.Join("bench-results", "2026-12-17-090507-tier2"); got != want {
		t.Fatalf("defaultBenchOut = %q, want %q", got, want)
	}
	b, err := os.ReadFile("../../.gitignore")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if l := strings.TrimSpace(line); l == benchResultsDir+"/" || l == "/"+benchResultsDir+"/" {
			return
		}
	}
	t.Errorf(".gitignore has no %s/ line: bench runs would land in the tree", benchResultsDir)
}
