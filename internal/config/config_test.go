package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func noEnv(string) (string, bool) { return "", false }

func envFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), noEnv)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	def := Default()
	if cfg.Herdr.Socket != def.Herdr.Socket || !strings.HasSuffix(cfg.Herdr.Socket, filepath.Join(".config", "herdr", "herdr.sock")) {
		t.Errorf("herdr.socket = %q", cfg.Herdr.Socket)
	}
	if !strings.HasSuffix(cfg.State.Path, filepath.Join("sheepdog", "state.json")) {
		t.Errorf("state.path = %q", cfg.State.Path)
	}
	if cfg.DebounceMS != 3000 || cfg.SnapshotIntervalS != 30 {
		t.Errorf("timing defaults = %d/%d", cfg.DebounceMS, cfg.SnapshotIntervalS)
	}
	if cfg.Aliases == nil || len(cfg.Aliases) != 0 {
		t.Errorf("aliases = %v, want empty map", cfg.Aliases)
	}
}

func TestLoadFileAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	body := `
data_dir = "/data"
debounce_ms = 1500

[herdr]
socket = "/tmp/file.sock"

[state]
path = "/data/s.json"

[aliases]
"w9:p1" = "auth"
"w9:p2" = "docs"
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := load(path, noEnv)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DataDir != "/data" || cfg.DebounceMS != 1500 || cfg.Herdr.Socket != "/tmp/file.sock" || cfg.State.Path != "/data/s.json" {
		t.Errorf("file values not applied: %+v", cfg)
	}
	if cfg.SnapshotIntervalS != 30 {
		t.Errorf("unset key should keep default, got %d", cfg.SnapshotIntervalS)
	}
	if cfg.Aliases["w9:p1"] != "auth" || cfg.Aliases["w9:p2"] != "docs" {
		t.Errorf("aliases = %v", cfg.Aliases)
	}

	cfg, err = load(path, envFrom(map[string]string{
		"SHEEPDOG_HERDR_SOCKET":        "/tmp/env.sock",
		"SHEEPDOG_STATE_PATH":          "/env/state.json",
		"SHEEPDOG_DATA_DIR":            "/env",
		"SHEEPDOG_DEBOUNCE_MS":         "250",
		"SHEEPDOG_SNAPSHOT_INTERVAL_S": "5",
	}))
	if err != nil {
		t.Fatalf("load with env: %v", err)
	}
	if cfg.Herdr.Socket != "/tmp/env.sock" || cfg.State.Path != "/env/state.json" || cfg.DataDir != "/env" {
		t.Errorf("env paths not applied: %+v", cfg)
	}
	if cfg.DebounceMS != 250 || cfg.SnapshotIntervalS != 5 {
		t.Errorf("env timings not applied: %d/%d", cfg.DebounceMS, cfg.SnapshotIntervalS)
	}
}

func TestStateFullFsync(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[state]\nfull_fsync = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(path, noEnv)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.State.FullFsync {
		t.Error("state.full_fsync from file not applied")
	}
	if !strings.Contains(cfg.String(), "state.full_fsync=true") {
		t.Errorf("String() = %q", cfg.String())
	}

	// Default is false, and the env override can turn it off again.
	def, err := load(filepath.Join(dir, "missing.toml"), noEnv)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if def.State.FullFsync {
		t.Error("state.full_fsync default should be false")
	}
	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_STATE_FULL_FSYNC": "false"}))
	if err != nil {
		t.Fatalf("load with env: %v", err)
	}
	if cfg.State.FullFsync {
		t.Error("SHEEPDOG_STATE_FULL_FSYNC=false should override the file")
	}

	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_STATE_FULL_FSYNC": "loud"})); err == nil {
		t.Error("non-bool SHEEPDOG_STATE_FULL_FSYNC should be an error")
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(bad, []byte("this is = not [toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(bad, noEnv); err == nil {
		t.Error("malformed file should fail")
	}
	if _, err := load(filepath.Join(dir, "none.toml"), envFrom(map[string]string{"SHEEPDOG_DEBOUNCE_MS": "soon"})); err == nil {
		t.Error("non-numeric SHEEPDOG_DEBOUNCE_MS should fail")
	}
	if _, err := load(filepath.Join(dir, "none.toml"), envFrom(map[string]string{"SHEEPDOG_SNAPSHOT_INTERVAL_S": "0"})); err == nil {
		t.Error("zero SHEEPDOG_SNAPSHOT_INTERVAL_S should fail")
	}
}

func TestLoadUsesRealEnv(t *testing.T) {
	t.Setenv("SHEEPDOG_HERDR_SOCKET", "/real/env.sock")
	cfg, err := Load(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Herdr.Socket != "/real/env.sock" {
		t.Errorf("Load did not read process env: %q", cfg.Herdr.Socket)
	}
	if s := cfg.String(); !strings.Contains(s, "/real/env.sock") {
		t.Errorf("String() = %q", s)
	}
}

// The Live voice defaults to gemini-live-1 on AI Studio and on Vertex AI
// (unverified there); a set model wins.
func TestGeminiDefaultModel(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "c.toml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, tc := range []struct{ body, want string }{
		{"", "gemini-live-1"},
		{"[gemini]\nbackend = \"vertex\"\n", "gemini-live-1"},
		{"[gemini]\nbackend = \"vertex\"\nmodel = \"gemini-x\"\n", "gemini-x"},
	} {
		cfg, err := load(write(tc.body), noEnv)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Gemini.Model != tc.want {
			t.Errorf("%q: model %q, want %q", tc.body, cfg.Gemini.Model, tc.want)
		}
	}
}

// One Gemini key is used. A setup from when several were (the numbered
// variables, api_keys in the file) keeps its first one and still loads.
func TestOneGeminiKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	const oldList = "api_keys = [\"\", \"file-a\", \"file-b\"]\n"
	for _, tc := range []struct {
		name, file string
		env        map[string]string
		want, old  string
	}{
		{"old list only", oldList, nil, "file-a", "file-b"},
		{"api_key before the old list", oldList + "api_key = \"file-k\"\n", nil, "file-k", "file-a file-b"},
		{"numbered only", "", map[string]string{"GEMINI_API_KEY": "", "GEMINI_API_KEY_1": "env-1"}, "env-1", ""},
		{"GEMINI_API_KEY first", oldList, map[string]string{"GEMINI_API_KEY_9": "env-9", "GEMINI_API_KEY": "env-0"}, "env-0", "env-9 file-a file-b"},
		{"the same key twice", "", map[string]string{"GEMINI_API_KEY": "env-0", "GEMINI_API_KEY_1": "env-0"}, "env-0", ""},
	} {
		if err := os.WriteFile(path, []byte("[gemini]\n"+tc.file), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := load(path, envFrom(tc.env))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if old := strings.Join(cfg.Gemini.OldKeys, " "); cfg.Gemini.APIKey != tc.want || old != tc.old {
			t.Errorf("%s: key %q, old %q; want %q, %q", tc.name, cfg.Gemini.APIKey, old, tc.want, tc.old)
		}
		if s := cfg.String(); strings.Contains(s, tc.want) || !strings.Contains(s, "gemini.api_key=set") {
			t.Errorf("%s: String leaks or omits the key: %s", tc.name, s)
		}
	}
}

// TestPendingTTL covers the one top-level knob the removed [llm] section
// used to be tested alongside: the pending-action TTL and its env
// override.
func TestPendingTTL(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), noEnv)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.PendingTTLS != 120 {
		t.Errorf("pending_ttl_s default = %d", cfg.PendingTTLS)
	}
	cfg, err = load(filepath.Join(t.TempDir(), "missing.toml"), envFrom(map[string]string{"SHEEPDOG_PENDING_TTL_S": "30"}))
	if err != nil {
		t.Fatalf("load with env: %v", err)
	}
	if cfg.PendingTTLS != 30 {
		t.Errorf("pending_ttl_s = %d", cfg.PendingTTLS)
	}
	if _, err := load(filepath.Join(t.TempDir(), "none.toml"), envFrom(map[string]string{"SHEEPDOG_PENDING_TTL_S": "0"})); err == nil {
		t.Error("zero SHEEPDOG_PENDING_TTL_S should fail")
	}
}

func TestWebPort(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), envFrom(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Web.Port != DefaultWebPort {
		t.Errorf("default web.port = %d", cfg.Web.Port)
	}
	if cfg.Web.Dev || cfg.Web.DevTestdataDir != "" {
		t.Errorf("web.dev on by default: %+v", cfg.Web)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[web]\nport = 8080\ndev = true\ndev_testdata_dir = \"/tmp/fixtures\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(path, envFrom(nil))
	if err != nil || cfg.Web.Port != 8080 {
		t.Errorf("file web.port = %d err=%v", cfg.Web.Port, err)
	}
	if !cfg.Web.Dev || cfg.Web.DevTestdataDir != "/tmp/fixtures" {
		t.Errorf("file web.dev = %+v", cfg.Web)
	}
	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_WEB_PORT": "9090"}))
	if err != nil || cfg.Web.Port != 9090 {
		t.Errorf("env web.port = %d err=%v", cfg.Web.Port, err)
	}
	if !strings.Contains(cfg.String(), "web.port=9090") {
		t.Errorf("String lacks web.port: %s", cfg)
	}
	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_WEB_PORT": "70000"})); err == nil {
		t.Error("bad SHEEPDOG_WEB_PORT should fail")
	}
}

func TestCLIConfig(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), envFrom(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CLI.Prefer != "auto" || cfg.CLI.CodexBin != "codex" || cfg.CLI.ClaudeBin != "claude" {
		t.Errorf("cli defaults = %+v", cfg.CLI)
	}
	if cfg.CLI.TimeoutS != 60 || cfg.CLI.MaxOutputKB != 16 {
		t.Errorf("cli timeout/cap defaults = %d/%d", cfg.CLI.TimeoutS, cfg.CLI.MaxOutputKB)
	}
	if cfg.CLI.ClaudeModel == "" || cfg.CLI.CodexReasoning == "" {
		t.Errorf("cli model/reasoning defaults = %+v", cfg.CLI)
	}
	if len(cfg.CLI.CodexCmd) == 0 || len(cfg.CLI.ClaudeCmd) == 0 {
		t.Error("default argv templates should not be empty")
	}
	for _, want := range []string{"{question}", "{cwd}", "{reasoning}"} {
		if !strings.Contains(strings.Join(cfg.CLI.CodexCmd, " "), want) {
			t.Errorf("codex_cmd missing %s placeholder: %v", want, cfg.CLI.CodexCmd)
		}
	}
	for _, want := range []string{"{question}", "{model}"} {
		if !strings.Contains(strings.Join(cfg.CLI.ClaudeCmd, " "), want) {
			t.Errorf("claude_cmd missing %s placeholder: %v", want, cfg.CLI.ClaudeCmd)
		}
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	body := `
[cli]
prefer = "codex"
codex_bin = "/usr/local/bin/codex"
codex_cmd = ["codex", "exec", "{question}"]
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(path, envFrom(nil))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.CLI.Prefer != "codex" || cfg.CLI.CodexBin != "/usr/local/bin/codex" {
		t.Errorf("file cli values not applied: %+v", cfg.CLI)
	}
	if len(cfg.CLI.CodexCmd) != 3 {
		t.Errorf("file codex_cmd not applied: %v", cfg.CLI.CodexCmd)
	}
	if cfg.CLI.ClaudeBin != "claude" {
		t.Errorf("unset cli key should keep default, got %q", cfg.CLI.ClaudeBin)
	}

	cfg, err = load(path, envFrom(map[string]string{
		"SHEEPDOG_CLI_PREFER":          "claude",
		"SHEEPDOG_CLI_CLAUDE_BIN":      "/opt/claude",
		"SHEEPDOG_CLI_CLAUDE_MODEL":    "claude-haiku-test",
		"SHEEPDOG_CLI_CODEX_REASONING": "high",
		"SHEEPDOG_CLI_TIMEOUT_S":       "10",
		"SHEEPDOG_CLI_MAX_OUTPUT_KB":   "4",
	}))
	if err != nil {
		t.Fatalf("load with env: %v", err)
	}
	if cfg.CLI.Prefer != "claude" || cfg.CLI.ClaudeBin != "/opt/claude" || cfg.CLI.ClaudeModel != "claude-haiku-test" {
		t.Errorf("env cli values not applied: %+v", cfg.CLI)
	}
	if cfg.CLI.CodexReasoning != "high" || cfg.CLI.TimeoutS != 10 || cfg.CLI.MaxOutputKB != 4 {
		t.Errorf("env cli values not applied: %+v", cfg.CLI)
	}
	if !strings.Contains(cfg.String(), "cli.prefer=claude") {
		t.Errorf("String lacks cli.prefer: %s", cfg)
	}

	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_CLI_TIMEOUT_S": "0"})); err == nil {
		t.Error("zero SHEEPDOG_CLI_TIMEOUT_S should fail")
	}
	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_CLI_MAX_OUTPUT_KB": "nope"})); err == nil {
		t.Error("non-numeric SHEEPDOG_CLI_MAX_OUTPUT_KB should fail")
	}
}

func TestSupervisorConfig(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.Chattiness != "chatty" || cfg.Supervisor.RecentMinutes != 30 {
		t.Errorf("supervisor defaults = %+v", cfg.Supervisor)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[supervisor]\nchattiness = \"quiet\"\nrecent_minutes = 5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(path, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.Chattiness != "quiet" || cfg.Supervisor.RecentMinutes != 5 {
		t.Errorf("from file = %+v", cfg.Supervisor)
	}
	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_SUPERVISOR_CHATTINESS": " Chatty ", "SHEEPDOG_SUPERVISOR_RECENT_MINUTES": "45"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.Chattiness != "chatty" || cfg.Supervisor.RecentMinutes != 45 {
		t.Errorf("env override = %+v", cfg.Supervisor)
	}
	if !strings.Contains(cfg.String(), "supervisor.chattiness=chatty supervisor.recent_minutes=45 supervisor.promise_ttl_s=7200") {
		t.Errorf("String() = %q", cfg.String())
	}
	for _, env := range []map[string]string{
		{"SHEEPDOG_SUPERVISOR_CHATTINESS": "loud"},
		{"SHEEPDOG_SUPERVISOR_RECENT_MINUTES": "0"},
		{"SHEEPDOG_SUPERVISOR_RECENT_MINUTES": "soon"},
	} {
		if _, err := load(path, envFrom(env)); err == nil {
			t.Errorf("%v should fail", env)
		}
	}
	if err := os.WriteFile(path, []byte("[supervisor]\nchattiness = \"LOUD\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(path, noEnv); err == nil || !strings.Contains(err.Error(), "supervisor.chattiness") {
		t.Errorf("bad level in file: %v", err)
	}
}

// TestSupervisorRepeatWindowConfig covers repeat_window_s on its own:
// default, file, env override, and validation (default() and validate()
// live outside TestSupervisorConfig above so a missing/bad file there
// cannot mask it).
func TestSupervisorRepeatWindowConfig(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.RepeatWindowS != 60 {
		t.Errorf("default repeat_window_s = %d, want 60", cfg.Supervisor.RepeatWindowS)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[supervisor]\nrepeat_window_s = 30\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(path, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.RepeatWindowS != 30 {
		t.Errorf("from file = %d, want 30", cfg.Supervisor.RepeatWindowS)
	}
	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_SUPERVISOR_REPEAT_WINDOW_S": "90"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.RepeatWindowS != 90 {
		t.Errorf("env override = %d, want 90", cfg.Supervisor.RepeatWindowS)
	}
	for _, env := range []map[string]string{
		{"SHEEPDOG_SUPERVISOR_REPEAT_WINDOW_S": "0"},
		{"SHEEPDOG_SUPERVISOR_REPEAT_WINDOW_S": "soon"},
	} {
		if _, err := load(path, envFrom(env)); err == nil {
			t.Errorf("%v should fail", env)
		}
	}
	if err := os.WriteFile(path, []byte("[supervisor]\nrepeat_window_s = 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(path, noEnv); err == nil || !strings.Contains(err.Error(), "supervisor.repeat_window_s") {
		t.Errorf("zero in file: %v", err)
	}
}

// TestSupervisorAuthoriseWindowConfig covers authorise_window_s on its own:
// default, file, env override, and validation (default() and validate()
// live outside TestSupervisorConfig above so a missing/bad file there
// cannot mask it).
func TestSupervisorAuthoriseWindowConfig(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.AuthoriseWindowS != 30 {
		t.Errorf("default authorise_window_s = %d, want 30", cfg.Supervisor.AuthoriseWindowS)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[supervisor]\nauthorise_window_s = 20\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(path, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.AuthoriseWindowS != 20 {
		t.Errorf("from file = %d, want 20", cfg.Supervisor.AuthoriseWindowS)
	}
	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_SUPERVISOR_AUTHORISE_WINDOW_S": "90"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Supervisor.AuthoriseWindowS != 90 {
		t.Errorf("env override = %d, want 90", cfg.Supervisor.AuthoriseWindowS)
	}
	for _, env := range []map[string]string{
		{"SHEEPDOG_SUPERVISOR_AUTHORISE_WINDOW_S": "0"},
		{"SHEEPDOG_SUPERVISOR_AUTHORISE_WINDOW_S": "soon"},
	} {
		if _, err := load(path, envFrom(env)); err == nil {
			t.Errorf("%v should fail", env)
		}
	}
	if err := os.WriteFile(path, []byte("[supervisor]\nauthorise_window_s = 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(path, noEnv); err == nil || !strings.Contains(err.Error(), "supervisor.authorise_window_s") {
		t.Errorf("zero in file: %v", err)
	}
}

// TestBrainReplyWaitConfig covers brain.reply_wait_s: default, file, env
// override, a negative value (the synchronous behaviour) accepted, and a
// non-integer env value refused.
func TestBrainReplyWaitConfig(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Brain.ReplyWaitS != 30 {
		t.Errorf("default reply_wait_s = %d, want 30", cfg.Brain.ReplyWaitS)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[brain]\nreply_wait_s = -1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(path, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Brain.ReplyWaitS != -1 {
		t.Errorf("from file = %d, want -1", cfg.Brain.ReplyWaitS)
	}
	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_BRAIN_REPLY_WAIT_S": "5"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Brain.ReplyWaitS != 5 {
		t.Errorf("env override = %d, want 5", cfg.Brain.ReplyWaitS)
	}
	if !strings.Contains(cfg.String(), "brain.reply_wait_s=5") {
		t.Errorf("String() = %s", cfg.String())
	}
	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_BRAIN_REPLY_WAIT_S": "soon"})); err == nil {
		t.Error("a non-integer SHEEPDOG_BRAIN_REPLY_WAIT_S was accepted")
	}
}

// Each provider starts on its own default model when nobody picked one, and
// a picked model (config file or env) stays.
func TestDefaultModelPerProvider(t *testing.T) {
	for provider, want := range map[string]string{"": "gemini-helium", "gemini": "gemini-helium", "anthropic": "claude-sonnet-5-6", "deepseek": "deepseek-flash", "vertex": "gemini-3.5-flash"} {
		env := map[string]string{}
		if provider != "" {
			env["SHEEPDOG_BRAIN_PROVIDER"] = provider
		}
		cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), envFrom(env))
		if err != nil || cfg.Brain.Model != want {
			t.Errorf("provider %q: model %q, want %q (%v)", provider, cfg.Brain.Model, want, err)
		}
		cfg, err = load(writeConfig(t, "[brain]\nmodel = \"gemini-3.5-flash\"\n"), envFrom(env))
		if err != nil || cfg.Brain.Model != "gemini-3.5-flash" {
			t.Errorf("provider %q: the model in config.toml became %q (%v)", provider, cfg.Brain.Model, err)
		}
		env["SHEEPDOG_BRAIN_MODEL"] = "claude-opus-5-5"
		if cfg, err = load(filepath.Join(t.TempDir(), "missing.toml"), envFrom(env)); err != nil || cfg.Brain.Model != "claude-opus-5-5" {
			t.Errorf("provider %q: the model in the env became %q (%v)", provider, cfg.Brain.Model, err)
		}
	}
}

func TestBrainConfig(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Brain.Enabled || cfg.Brain.Model != DefaultBrainModel || cfg.Brain.MaxSteps != 6 || cfg.Brain.UtteranceTimeoutS != 25 || cfg.Brain.AnnounceTurnTimeoutS != 6 || cfg.Brain.WindowTokens != 12000 || cfg.Brain.PruneAfterTurns != 2 {
		t.Errorf("brain defaults = %+v", cfg.Brain)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	body := "[brain]\nenabled = false\nmodel = \"file-model\"\nmax_steps = 3\nwindow_tokens = 1000\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(path, envFrom(map[string]string{
		"SHEEPDOG_BRAIN_ENABLED": "true", "SHEEPDOG_BRAIN_MODEL": "env-model",
		"SHEEPDOG_BRAIN_UTTERANCE_TIMEOUT_S": "9", "SHEEPDOG_BRAIN_ANNOUNCE_TURN_TIMEOUT_S": "4", "SHEEPDOG_BRAIN_PRUNE_AFTER_TURNS": "1",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Brain.Enabled || cfg.Brain.Model != "env-model" || cfg.Brain.MaxSteps != 3 || cfg.Brain.UtteranceTimeoutS != 9 || cfg.Brain.AnnounceTurnTimeoutS != 4 || cfg.Brain.WindowTokens != 1000 || cfg.Brain.PruneAfterTurns != 1 {
		t.Errorf("brain = %+v", cfg.Brain)
	}
	if !strings.Contains(cfg.String(), "brain.model=env-model") || !strings.Contains(cfg.String(), "brain.utterance_timeout_s=9") {
		t.Errorf("String() = %s", cfg.String())
	}

	for name, env := range map[string]map[string]string{
		"enabled":   {"SHEEPDOG_BRAIN_ENABLED": "maybe"},
		"max_steps": {"SHEEPDOG_BRAIN_MAX_STEPS": "0"},
		"window":    {"SHEEPDOG_BRAIN_WINDOW_TOKENS": "-1"},
	} {
		if _, err := load(filepath.Join(t.TempDir(), "missing.toml"), envFrom(env)); err == nil {
			t.Errorf("%s: bad value accepted", name)
		}
	}
	if err := os.WriteFile(path, []byte("[brain]\nmodel = \"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(path, noEnv); err == nil {
		t.Error("empty brain.model accepted")
	}
}

// brain.provider and the [deepseek] section: defaults, file values, env
// overrides (DEEPSEEK_API_KEY like GEMINI_API_KEY, SHEEPDOG_DEEPSEEK_*
// for the rest), validation of the provider and the effort, and a
// String() that says whether the key is set but never what it is.
func TestDeepSeekConfig(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Brain.Provider != "gemini" || cfg.DeepSeek.APIKey != "" || cfg.DeepSeek.BaseURL != "https://api.deepseek.com" || !cfg.DeepSeek.Thinking || cfg.DeepSeek.ReasoningEffort != "low" {
		t.Errorf("defaults = %+v / %q", cfg.DeepSeek, cfg.Brain.Provider)
	}
	if s := cfg.String(); !strings.Contains(s, "deepseek.api_key=unset") || !strings.Contains(s, "brain.provider=gemini") || !strings.Contains(s, "deepseek.reasoning_effort=low") {
		t.Errorf("String() = %s", s)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	body := "[brain]\nprovider = \"deepseek\"\n[deepseek]\napi_key = \"sk-file\"\nbase_url = \"http://file\"\nthinking = false\nreasoning_effort = \"high\"\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(path, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Brain.Provider != "deepseek" || cfg.DeepSeek.APIKey != "sk-file" || cfg.DeepSeek.BaseURL != "http://file" || cfg.DeepSeek.Thinking || cfg.DeepSeek.ReasoningEffort != "high" {
		t.Errorf("file = %+v / %q", cfg.DeepSeek, cfg.Brain.Provider)
	}
	cfg, err = load(path, envFrom(map[string]string{"DEEPSEEK_API_KEY": "sk-env", "SHEEPDOG_DEEPSEEK_BASE_URL": "http://env", "SHEEPDOG_DEEPSEEK_THINKING": "true", "SHEEPDOG_DEEPSEEK_REASONING_EFFORT": " MAX ", "SHEEPDOG_BRAIN_PROVIDER": " Gemini "}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Brain.Provider != "gemini" || cfg.DeepSeek.APIKey != "sk-env" || cfg.DeepSeek.BaseURL != "http://env" || !cfg.DeepSeek.Thinking || cfg.DeepSeek.ReasoningEffort != "max" {
		t.Errorf("env = %+v / %q", cfg.DeepSeek, cfg.Brain.Provider)
	}
	if s := cfg.String(); !strings.Contains(s, "deepseek.api_key=set") || strings.Contains(s, "sk-env") {
		t.Errorf("String() leaks or misreports the key: %s", s)
	}
	// An empty DEEPSEEK_API_KEY does not clear a file key (like the
	// Gemini pool).
	if cfg, err := load(path, envFrom(map[string]string{"DEEPSEEK_API_KEY": ""})); err != nil || cfg.DeepSeek.APIKey != "sk-file" {
		t.Errorf("empty env key: %v %q", err, cfg.DeepSeek.APIKey)
	}
	for name, env := range map[string]map[string]string{
		"provider": {"SHEEPDOG_BRAIN_PROVIDER": "openai"},
		"effort":   {"SHEEPDOG_DEEPSEEK_REASONING_EFFORT": "medium"},
		"thinking": {"SHEEPDOG_DEEPSEEK_THINKING": "maybe"},
		"base_url": {"SHEEPDOG_DEEPSEEK_BASE_URL": " "},
	} {
		if _, err := load(filepath.Join(t.TempDir(), "missing.toml"), envFrom(env)); err == nil {
			t.Errorf("%s: bad value accepted", name)
		}
	}
}

// TestWebBind covers the web.bind defaults, file and env overrides, the
// shell switch and web.advertise, and IsLoopback's classification. An
// old file with web.token or web.shell_lan still loads: the keys are
// ignored.
func TestWebBind(t *testing.T) {
	def := Default()
	if def.Web.Bind != "127.0.0.1" || !def.Web.Shell || !def.Web.IsLoopback() {
		t.Errorf("defaults = %+v", def.Web)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	body := "[web]\nbind = \"0.0.0.0\"\ntoken = \"old-token\"\nshell_lan = true\nshell = false\nadvertise = [\"100.101.1.1:7777\"]\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(path, noEnv)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Web.Bind != "0.0.0.0" || cfg.Web.Shell || cfg.Web.IsLoopback() || len(cfg.Web.Advertise) != 1 {
		t.Errorf("file values = %+v", cfg.Web)
	}
	if s := cfg.String(); strings.Contains(s, "old-token") || !strings.Contains(s, "web.advertise=100.101.1.1:7777") {
		t.Errorf("String() = %s", s)
	}

	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_WEB_BIND": "192.168.1.5", "SHEEPDOG_WEB_SHELL": "true", "SHEEPDOG_WEB_ADVERTISE": "100.101.1.1:7777, router.example:8443"}))
	if err != nil {
		t.Fatalf("load with env: %v", err)
	}
	if cfg.Web.Bind != "192.168.1.5" || !cfg.Web.Shell || len(cfg.Web.Advertise) != 2 || cfg.Web.Advertise[1] != "router.example:8443" {
		t.Errorf("env values = %+v", cfg.Web)
	}
	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_WEB_SHELL": "maybe"})); err == nil {
		t.Error("SHEEPDOG_WEB_SHELL=maybe loaded")
	}

	for _, bind := range []string{"127.0.0.1", "localhost", "::1"} {
		if w := (Web{Bind: bind}); !w.IsLoopback() {
			t.Errorf("IsLoopback(%q) = false, want true", bind)
		}
	}
	for _, bind := range []string{"0.0.0.0", "192.168.1.5", "100.64.0.1", "", "not-an-ip"} {
		if w := (Web{Bind: bind}); w.IsLoopback() {
			t.Errorf("IsLoopback(%q) = true, want false", bind)
		}
	}
}

// [push.apns] is empty (disabled) by default, read from the file,
// overridden by SHEEPDOG_APNS_*, and String() never prints the key path.
func TestPushAPNsConfig(t *testing.T) {
	if d := Default().Push.APNs; d != (APNs{}) {
		t.Errorf("default push.apns = %+v, want empty", d)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[push.apns]\nkey_path = \"/secret/AuthKey.p8\"\nkey_id = \"KID\"\nteam_id = \"TEAM\"\ntopic = \"com.example\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(path, envFrom(map[string]string{"SHEEPDOG_APNS_TOPIC": "com.example.env", "SHEEPDOG_APNS_KEY_ID": "KID2"}))
	if err != nil {
		t.Fatal(err)
	}
	want := APNs{KeyPath: "/secret/AuthKey.p8", KeyID: "KID2", TeamID: "TEAM", Topic: "com.example.env"}
	if cfg.Push.APNs != want {
		t.Errorf("push.apns = %+v, want %+v", cfg.Push.APNs, want)
	}
	s := cfg.String()
	if strings.Contains(s, "/secret") || !strings.Contains(s, "push.apns.key_path=set") || !strings.Contains(s, "push.apns.topic=com.example.env") {
		t.Errorf("String() = %s", s)
	}
}

// push.mode: unset picks apns when [push.apns] is complete (an existing
// self-built setup keeps working), else the relay at its default URL; an
// explicit mode wins; SHEEPDOG_PUSH_* override; a bad mode or relay URL
// is refused.
func TestPushModeConfig(t *testing.T) {
	d := Default()
	if d.Push.Mode != "" || d.Push.EffectiveMode() != PushModeRelay || d.Push.Relay.URL != DefaultRelayURL {
		t.Errorf("default push = %+v (mode %s)", d.Push, d.Push.EffectiveMode())
	}
	apns := APNs{KeyPath: "/k.p8", KeyID: "K", TeamID: "T", Topic: "com.example"}
	if m := (Push{APNs: apns}).EffectiveMode(); m != PushModeAPNs {
		t.Errorf("complete [push.apns], no mode: %s, want apns", m)
	}
	partial := apns
	partial.KeyID = ""
	if m := (Push{APNs: partial}).EffectiveMode(); m != PushModeRelay {
		t.Errorf("partial [push.apns], no mode: %s, want relay", m)
	}
	if m := (Push{Mode: PushModeRelay, APNs: apns}).EffectiveMode(); m != PushModeRelay {
		t.Errorf("explicit relay: %s", m)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[push]\nmode = \"relay\"\n[push.relay]\nurl = \"https://relay.example\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(path, envFrom(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Push.Mode != PushModeRelay || cfg.Push.Relay.URL != "https://relay.example" {
		t.Errorf("from file: %+v", cfg.Push)
	}
	if s := cfg.String(); !strings.Contains(s, "push.mode=relay push.relay.url=https://relay.example") {
		t.Errorf("String() = %s", s)
	}
	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_PUSH_MODE": "off", "SHEEPDOG_PUSH_RELAY_URL": "https://mine.example"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Push.Mode != PushModeOff || cfg.Push.Relay.URL != "https://mine.example" {
		t.Errorf("from env: %+v", cfg.Push)
	}
	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_PUSH_MODE": "carrier-pigeon"})); err == nil || !strings.Contains(err.Error(), "push.mode") {
		t.Errorf("bad mode: %v", err)
	}
	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_PUSH_RELAY_URL": "relay.example"})); err == nil || !strings.Contains(err.Error(), "push.relay.url") {
		t.Errorf("bad url: %v", err)
	}
}

func TestAssistantsGatewayURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	_ = os.WriteFile(path, []byte("[assistants]\ngateway_url = \"https://gateway.example\"\n"), 0o600)
	cfg, err := load(path, noEnv)
	if err != nil || cfg.Assistants.GatewayURL != "https://gateway.example" || !strings.Contains(cfg.String(), "assistants.gateway_url=https://gateway.example") || Default().Assistants.GatewayURL != DefaultGatewayURL {
		t.Errorf("from file: %+v, %v", cfg.Assistants, err)
	}
	off := filepath.Join(t.TempDir(), "off.toml")
	_ = os.WriteFile(off, []byte("[assistants]\ngateway_url = \"\"\n"), 0o600)
	if cfg, err := load(off, noEnv); err != nil || cfg.Assistants.GatewayURL != "" {
		t.Errorf("an empty address does not turn it off: %+v, %v", cfg.Assistants, err)
	}
	for url, ok := range map[string]bool{"": true, "https://mine.example/": true, "http://mine.example": false, "mine.example": false, "https://mine.example/path": false,
		"https://mine.example?x=1": false, "https://mine.example#": false, "https://:443": false, "https://mine.example ": false, "https://me:a@hunter2" + "@mine.example": false, "https://me:hunter2/%zz" + "@mine.example": false} {
		cfg, err := load(path, envFrom(map[string]string{"SHEEPDOG_ASSISTANTS_GATEWAY_URL": url}))
		if (err == nil) != ok || ok && cfg.Assistants.GatewayURL != url || !ok && (!strings.Contains(err.Error(), "assistants.gateway_url") || strings.Contains(err.Error(), "hunter2")) {
			t.Errorf("%q: %+v, %v", url, cfg.Assistants, err)
		}
		cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_PUSH_RELAY_URL": url}))
		if s := fmt.Sprint(cfg, err); strings.Contains(s, "hunter2") || (err == nil) != strings.HasPrefix(url, "http") { // a bad one must not stop the daemon
			t.Errorf("relay %q: %s", url, s)
		}
	}
}

// The host of the shared gateway stands in three places. One typed wrong would send every
// computer to an address where nobody answers.
func TestDefaultGatewayIsTheSharedOne(t *testing.T) {
	var w struct {
		Env struct {
			Shared struct {
				Routes []struct{ Pattern string }
				Vars   struct {
					Host string `toml:"PUBLIC_HOST"`
				}
			}
		}
	}
	_, err := toml.DecodeFile("../../gateway/wrangler.toml", &w)
	s := w.Env.Shared
	if err != nil || len(s.Routes) != 1 || s.Vars.Host == "" || s.Routes[0].Pattern != s.Vars.Host {
		t.Fatalf("gateway/wrangler.toml [env.shared]: %+v, %v: want one host, in routes and in PUBLIC_HOST", s, err)
	}
	if DefaultGatewayURL != "https://"+s.Vars.Host {
		t.Errorf("DefaultGatewayURL = %q, the shared gateway answers on %q", DefaultGatewayURL, s.Vars.Host)
	}
}

func TestWebFiles(t *testing.T) {
	if !Default().Web.Files {
		t.Fatal("files should default on")
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[web]\nfiles = false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(path, noEnv)
	if err != nil || cfg.Web.Files {
		t.Fatalf("file: config=%+v err=%v", cfg.Web, err)
	}
	if !strings.Contains(cfg.String(), "web.files=false") {
		t.Error("config output missing web.files")
	}
	cfg, err = load(path, envFrom(map[string]string{"SHEEPDOG_WEB_FILES": "true"}))
	if err != nil || !cfg.Web.Files {
		t.Fatalf("env: config=%+v err=%v", cfg.Web, err)
	}
	if _, err := load(path, envFrom(map[string]string{"SHEEPDOG_WEB_FILES": "maybe"})); err == nil {
		t.Error("invalid boolean accepted")
	}
}
