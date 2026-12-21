package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/bench"
	"github.com/kccarlos/herdr-sheepdog/internal/bench/speech"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/eval"
)

// benchResultsDir is where `bench run` writes when --out is not given. It is
// gitignored (.gitignore) and protected from retention and log redaction
// (internal/eventlog, internal/brain), so run data is kept but never lands
// in the tree: the dev/bench/results folder it replaced grew to 819 MB.
const benchResultsDir = "bench-results"

// defaultBenchOut is the run folder for one campaign under benchResultsDir,
// relative to the current directory: <date>-<time>-<kind>.
func defaultBenchOut(kind string, now time.Time) string {
	return filepath.Join(benchResultsDir, now.Format("2006-01-02-150405")+"-"+kind)
}

func printBenchUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog bench <calibrate|run|render|validate|report|rejudge|northstar> [flags]")
	fprintln(w, "")
	fprintln(w, "The voice benchmark (dev/reference/bench.md): synthetic speech (Gemini TTS on")
	fprintln(w, "AI Studio or Vertex) from a phone emulator into scratch daemons on ports 7790-7792 with the")
	fprintln(w, "real voice model and orchestrator over a mock herdr scripted from the eval sim worlds.")
	fprintln(w, "")
	fprintln(w, "  calibrate  TTS clips -> Gemini Live input transcription WER per voice,")
	fprintln(w, "             language and noise; saves 10 sample clips for listening")
	fprintln(w, "  run        a tier-2 campaign over testdata/bench/scenarios (costs money);")
	fprintln(w, "             --tier 3: real daemon, real herdr session, real workers")
	fprintln(w, "             (sheepdog bench run --tier 3 --help)")
	fprintln(w, "  render     pre-render the scenarios' opening lines and write the manifest")
	fprintln(w, "  validate   check the scenario files offline")
	fprintln(w, "  report     rebuild report.json / report.md from a campaign's runs/")
	fprintln(w, "  rejudge    ask a finished campaign's judge items again with another judge")
	fprintln(w, "             (tier 1 or 2; no conversation is run again)")
	fprintln(w, "  northstar  the north-star block and programmatic checks of a result")
	fprintln(w, "             directory (tier 1, 2 or 3), or A vs B with --vs (offline)")
	fprintln(w, "")
	fprintln(w, "Run `sheepdog bench <sub> -h` for the flags.")
}

func runBench(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		printBenchUsage(stderr)
		return 2
	}
	switch args[0] {
	case "calibrate":
		return runBenchCalibrate(ctx, args[1:], stdout, stderr)
	case "run":
		return runBenchRun(ctx, args[1:], stdout, stderr)
	case "render":
		return runBenchRender(ctx, args[1:], stdout, stderr)
	case "validate":
		return runBenchValidate(ctx, args[1:], stdout, stderr)
	case "report":
		return runBenchReport(ctx, args[1:], stdout, stderr)
	case "rejudge":
		return runBenchRejudge(ctx, args[1:], stdout, stderr)
	case "northstar":
		return runBenchNorthStar(ctx, args[1:], stdout, stderr)
	case "-h", "--help", "help":
		printBenchUsage(stdout)
		return 0
	}
	fprintf(stderr, "sheepdog bench: unknown subcommand %q\n", args[0])
	printBenchUsage(stderr)
	return 2
}

// benchCommon are the flags every live bench subcommand shares.
type benchCommon struct {
	configPath, envFile, cacheDir, ttsBackend, ttsModel, scratch string
	noGemini                                                     bool
}

func (b *benchCommon) register(fs *flag.FlagSet) {
	fs.StringVar(&b.configPath, "config", "", "config file (default ~/.config/sheepdog/config.toml)")
	fs.StringVar(&b.envFile, "env-file", "", "load KEY=VALUE lines first (default ./.env if present)")
	fs.StringVar(&b.cacheDir, "cache-dir", defaultBenchCache(), "rendered speech cache")
	fs.StringVar(&b.ttsBackend, "tts-backend", "", "Gemini TTS backend: aistudio or vertex (default aistudio when "+benchKeyEnv+" is set and the Vertex keys are not)")
	fs.StringVar(&b.ttsModel, "tts-model", "", "Gemini TTS model (default "+speech.AIStudioModel+" on aistudio, "+speech.DefaultModel+" on vertex)")
	fs.StringVar(&b.scratch, "scratch", "", "scratch directory for the daemons, kept afterwards (default a temp dir, removed at the end)")
	fs.BoolVar(&b.noGemini, "say", false, "render with macOS say only (no Gemini TTS)")
}

func defaultBenchCache() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "sheepdog-bench", "tts")
}

// load reads the env file and the config.
func (b *benchCommon) load(stderr io.Writer) (config.Config, bool) {
	if code, ok := loadServeEnvFile(b.envFile, stderr); !ok || code != 0 {
		return config.Config{}, false
	}
	cfg, err := config.Load(b.configPath)
	if err != nil {
		fprintf(stderr, "sheepdog bench: %v\n", err)
		return cfg, false
	}
	return cfg, true
}

// synths are the cached Gemini TTS (say behind it) and the cached say.
func (b *benchCommon) synths(cfg config.Config, stderr io.Writer) (speech.Synth, speech.Synth, error) {
	backend := orDefaultStr(b.ttsBackend, googleBackendDefault(cfg.Gemini.Vertex.APIKey, cfg.Gemini.Vertex.Project))
	return benchSynths(backend, cfg.Gemini.Vertex.APIKey, cfg.Gemini.Vertex.Project, b.cacheDir, b.ttsModel, b.noGemini, stderr)
}

// benchKeyEnv is the AI Studio key the bench's own Google calls use (TTS,
// the simulated user, an aistudio voice), never the user's GEMINI_API_KEY
// pool.
const benchKeyEnv = "BENCH_GEMINI_API_KEY"

// googleBackendDefault is the default of --tts-backend, --simuser and
// --voice-backend (tier 3): aistudio when BENCH_GEMINI_API_KEY is set and
// the Vertex key and project are not, else vertex (as before).
func googleBackendDefault(vertexKey, vertexProject string) string {
	if os.Getenv(benchKeyEnv) != "" && (vertexKey == "" || vertexProject == "") {
		return eval.BackendAIStudio
	}
	return eval.BackendVertex
}

// benchVoice points the scratch daemons' voice at backend and model (""
// keeps the config's). An aistudio voice runs on BENCH_GEMINI_API_KEY
// alone, never the user's own key pool.
func benchVoice(cfg *config.Config, backend, model string) error {
	if backend != "" {
		cfg.Gemini.Backend = backend
	}
	if model != "" {
		cfg.Gemini.Model = model
	}
	switch cfg.Gemini.Backend {
	case eval.BackendAIStudio:
		key := os.Getenv(benchKeyEnv)
		if key == "" {
			return errors.New("an aistudio voice needs " + benchKeyEnv)
		}
		cfg.Gemini.APIKeys = []string{key}
	case eval.BackendVertex:
	default:
		return fmt.Errorf("unknown voice backend %q (aistudio or vertex)", cfg.Gemini.Backend)
	}
	return nil
}

// benchSynths builds the speech renderers: Gemini TTS on backend
// (aistudio or vertex) behind a cache, with macOS say behind it (sayOnly:
// say alone).
func benchSynths(backend, vertexKey, project, cacheDir, ttsModel string, sayOnly bool, stderr io.Writer) (speech.Synth, speech.Synth, error) {
	say := &speech.Cache{Dir: cacheDir, Inner: &speech.Say{CacheDir: filepath.Join(cacheDir, "say-raw")}}
	if sayOnly {
		return say, say, nil
	}
	var g *speech.Gemini
	var err error
	switch backend {
	case eval.BackendAIStudio:
		g, err = speech.NewGeminiAIStudio(os.Getenv(benchKeyEnv), ttsModel)
	case eval.BackendVertex:
		g, err = speech.NewGemini(vertexKey, project, ttsModel)
	default:
		err = fmt.Errorf("unknown TTS backend %q (aistudio or vertex)", backend)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("gemini tts: %w (or pass --say)", err)
	}
	warn := func(r speech.Request, err error) {
		fprintf(stderr, "tts: %q: %v\n", r.Text, err)
	}
	return speech.Fallback{Synths: []speech.Synth{&speech.Cache{Dir: cacheDir, Inner: g}, say}, Warn: warn}, say, nil
}

// scratchDir returns --scratch, kept for inspection, or a temp dir that
// cleanup removes.
func (b *benchCommon) scratchDir() (dir string, cleanup func(), err error) {
	if b.scratch != "" {
		return b.scratch, func() {}, os.MkdirAll(b.scratch, 0o755)
	}
	dir, err = os.MkdirTemp("", "sheepdog-bench-")
	if err != nil {
		return "", nil, err
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

func runBenchCalibrate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bench calibrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var common benchCommon
	common.register(fs)
	port := fs.Int("port", bench.DefaultPorts[0], "scratch daemon port")
	out := fs.String("out", "", "write calibration.json and calibration.md here")
	samples := fs.String("samples", "", "save 10 sample clips + transcripts here (default ~/Documents/sheepdog-voice-bench/calibration-<date>)")
	limit := fs.Int("limit", 0, "only the first N clips of the plan")
	seed := fs.Int64("seed", 1, "plan seed (disfluencies)")
	gate := fs.String("gate", "ios", "capture gate: ios, web or off")
	gateOpen := fs.Bool("gate-starts-open", false, "start the ios gate open (no silence on at connect)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	cfg, ok := common.load(stderr)
	if !ok {
		return 1
	}
	syn, say, err := common.synths(cfg, stderr)
	if err != nil {
		fprintf(stderr, "sheepdog bench calibrate: %v\n", err)
		return 1
	}
	dir, cleanup, err := common.scratchDir()
	if err != nil {
		fprintf(stderr, "sheepdog bench calibrate: %v\n", err)
		return 1
	}
	defer cleanup()
	if *samples == "" {
		home, _ := os.UserHomeDir()
		*samples = filepath.Join(home, "Documents", "sheepdog-voice-bench", "calibration-"+time.Now().Format("2006-01-02"))
	}
	plan := bench.CalibrationPlan(*seed)
	if *limit > 0 && *limit < len(plan) {
		plan = plan[:*limit]
	}
	fprintf(stderr, "calibration: %d clips, scratch daemon on :%d (%s)\n", len(plan), *port, dir)
	rep, err := bench.Calibrate(ctx, bench.CalibrationOptions{
		Daemon: bench.DaemonOptions{Config: cfg, Port: *port, Dir: filepath.Join(dir, "calibrate"), Log: stderr},
		Synth:  syn, Say: say, Plan: plan, SamplesDir: *samples, Log: stderr, Gate: *gate, GateStartsOpen: *gateOpen,
	})
	if err != nil {
		fprintf(stderr, "sheepdog bench calibrate: %v\n", err)
		if len(rep.Results) == 0 {
			return 1
		}
	}
	bench.WriteCalibrationMarkdown(stdout, rep)
	if *out != "" {
		if err := os.MkdirAll(*out, 0o755); err != nil {
			fprintf(stderr, "sheepdog bench calibrate: %v\n", err)
			return 1
		}
		j, _ := json.MarshalIndent(rep, "", "  ")
		_ = os.WriteFile(filepath.Join(*out, "calibration.json"), j, 0o644)
		f, err := os.Create(filepath.Join(*out, "calibration.md"))
		if err == nil {
			bench.WriteCalibrationMarkdown(f, rep)
			_ = f.Close()
		}
	}
	return 0
}

const (
	defaultBenchScenarios = "testdata/bench/scenarios/*.json"
	defaultBenchSims      = "testdata/eval/sim/*.json"
	defaultBenchManifest  = "testdata/bench/openings.json"
)

func loadBenchScenarios(glob, sims, filter string) ([]bench.Scenario, error) {
	scs, err := bench.LoadScenarios(glob, sims)
	if err != nil {
		return nil, err
	}
	if filter == "" {
		return scs, nil
	}
	var out []bench.Scenario
	for _, s := range scs {
		for _, f := range strings.Split(filter, ",") {
			if f != "" && (strings.Contains(s.ID, f) || s.Category == f) {
				out = append(out, s)
				break
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no scenario matches %q", filter)
	}
	return out, nil
}

func runBenchValidate(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bench validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	scen := fs.String("scenarios", defaultBenchScenarios, "scenario files")
	sims := fs.String("sim", defaultBenchSims, "eval sim files (from_sim)")
	manifest := fs.String("manifest", defaultBenchManifest, "openings manifest")
	fixtures := fs.String("fixtures", "testdata/herdr", "screen fixtures")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	scs, err := bench.LoadScenarios(*scen, *sims)
	if err != nil {
		fprintf(stderr, "sheepdog bench validate: %v\n", err)
		return 1
	}
	bad := 0
	for _, s := range scs {
		if _, err := eval.ResolveScreens(s.SimScenario, *fixtures); err != nil {
			fprintf(stderr, "%s: %v\n", s.ID, err)
			bad++
		}
	}
	m, err := bench.LoadManifest(*manifest)
	if err != nil {
		fprintf(stderr, "sheepdog bench validate: manifest: %v\n", err)
		return 1
	}
	for _, p := range m.Check(scs) {
		fprintln(stderr, p)
		bad++
	}
	counts := bench.CategoryCounts(scs)
	var parts []string
	for _, c := range bench.SortedCategories(counts) {
		parts = append(parts, fmt.Sprintf("%s %d", c, counts[c]))
	}
	fprintf(stdout, "bench: %d scenarios (%s), %d openings pinned\n", len(scs), strings.Join(parts, ", "), len(m.Openings))
	if bad > 0 {
		return 1
	}
	return 0
}

func runBenchRender(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bench render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var common benchCommon
	common.register(fs)
	scen := fs.String("scenarios", defaultBenchScenarios, "scenario files")
	sims := fs.String("sim", defaultBenchSims, "eval sim files (from_sim)")
	manifest := fs.String("manifest", defaultBenchManifest, "openings manifest to write")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	cfg, ok := common.load(stderr)
	if !ok {
		return 1
	}
	syn, _, err := common.synths(cfg, stderr)
	if err != nil {
		fprintf(stderr, "sheepdog bench render: %v\n", err)
		return 1
	}
	scs, err := bench.LoadScenarios(*scen, *sims)
	if err != nil {
		fprintf(stderr, "sheepdog bench render: %v\n", err)
		return 1
	}
	m, err := bench.RenderOpenings(ctx, syn, scs)
	if err != nil {
		fprintf(stderr, "sheepdog bench render: %v\n", err)
		return 1
	}
	for _, o := range m.Openings {
		if o.Source != "gemini" {
			fprintf(stderr, "warning: %s rendered by %s, not Gemini TTS\n", o.Scenario, o.Source)
		}
	}
	if err := m.Save(*manifest); err != nil {
		fprintf(stderr, "sheepdog bench render: %v\n", err)
		return 1
	}
	fprintf(stdout, "rendered %d openings into %s; manifest %s\n", len(m.Openings), common.cacheDir, *manifest)
	return 0
}

func runBenchRun(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if wantsTier3(args) {
		// Tier 3: real herdr session, real workers (bench_tier3.go).
		return runBenchTier3(ctx, args, stdout, stderr)
	}
	fs := flag.NewFlagSet("bench run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var common benchCommon
	common.register(fs)
	tier := fs.Int("tier", 2, "benchmark tier (2 here; --tier 3 runs bench_tier3.go: real herdr workers)")
	scen := fs.String("scenarios", defaultBenchScenarios, "scenario files")
	sims := fs.String("sim", defaultBenchSims, "eval sim files (from_sim)")
	manifest := fs.String("manifest", defaultBenchManifest, "openings manifest")
	filter := fs.String("filter", "", "comma-separated scenario id substrings or categories")
	repeat := fs.Int("repeat", 1, "runs per scenario")
	repeatStart := fs.Int("repeat-start", 1, "index of the first repeat (seeds follow it: one block = one --repeat-start N with --repeat 1)")
	budget := fs.Float64("budget-usd", 0, "stop starting runs once the estimated spend reaches this (0 = no limit)")
	out := fs.String("out", "", "output directory (report.json, report.md, runs/, events/); default "+benchResultsDir+"/<time>-tier2, gitignored")
	portsFlag := fs.String("ports", "7790,7791,7792", "scratch daemon ports (one parallel worker each)")
	parallel := fs.Int("parallel", 3, "conversations at once (at most the number of ports)")
	fixtures := fs.String("fixtures", "testdata/herdr", "screen fixtures")
	simuser := fs.String("simuser", "", "simulated user backend: aistudio, vertex, deepseek, ollama or fake (the scripts); default as --tts-backend")
	simuserModel := fs.String("simuser-model", "", "simulated user model (default "+eval.DefaultVertexModel+")")
	judge := fs.String("judge", "", "judge backend: claude (default; SHEEPDOG_JUDGE overrides), vertex, ollama or fake")
	judgeModel := fs.String("judge-model", "", "judge model (default sonnet for claude, "+eval.DefaultVertexModel+" for vertex)")
	saveAudio := fs.String("save-audio", "", "also write each run's mic and bot audio as WAV here (outside the repo)")
	brainProvider := fs.String("brain-provider", "", "scratch daemons' orchestrator provider (default deepseek; the fault scenarios need deepseek)")
	brainModel := fs.String("brain-model", "", "scratch daemons' orchestrator model (default deepseek-flash)")
	voiceBackend := fs.String("voice-backend", "", "scratch daemons' gemini.backend: aistudio (key from "+benchKeyEnv+") or vertex (default: the config's)")
	voiceModel := fs.String("voice-model", "", "scratch daemons' gemini.model, the Live model (default: the config's)")
	promptsDir := fs.String("prompts-dir", "", "scratch daemons' prompts.dir: override prompt files for an A/B arm (assistant.md, USER.md, svp/SOUL.md, svp/RULES.md; files left out stay embedded); empty uses the config's")
	personasFlag := fs.String("personas", "", "simulated-user personas rotated by repeat: rotate, or a list of terse, rambling, zh, impatient, vague (default: each scenario's own)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	personas, err := eval.ParsePersonas(*personasFlag)
	if err != nil {
		fprintf(stderr, "sheepdog bench run: --personas: %v\n", err)
		return 2
	}
	if *tier != 2 {
		fprintln(stderr, "sheepdog bench run: --tier must be 2 or 3")
		return 2
	}
	if *repeat < 1 || *repeatStart < 1 || *budget < 0 {
		fprintln(stderr, "sheepdog bench run: --repeat >= 1; --repeat-start >= 1; --budget-usd >= 0")
		return 2
	}
	if *out == "" {
		*out = defaultBenchOut("tier2", time.Now())
		fprintf(stderr, "sheepdog bench run: writing to %s\n", *out)
	}
	var ports []int
	for _, p := range strings.Split(*portsFlag, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n <= 0 || n == 7777 {
			fprintf(stderr, "sheepdog bench run: bad port %q (never 7777, the user's daemon)\n", p)
			return 2
		}
		ports = append(ports, n)
	}
	if *parallel < 1 {
		*parallel = 1
	}
	if *parallel < len(ports) {
		ports = ports[:*parallel]
	}
	cfg, ok := common.load(stderr)
	if !ok {
		return 1
	}
	if err := benchVoice(&cfg, *voiceBackend, *voiceModel); err != nil {
		fprintf(stderr, "sheepdog bench run: %v\n", err)
		return 1
	}
	if *simuser == "" {
		*simuser = googleBackendDefault(cfg.Gemini.Vertex.APIKey, cfg.Gemini.Vertex.Project)
	}
	promptsLine := ""
	if *promptsDir != "" {
		// An A/B arm: every prompt file there (svp/ included) must be
		// taken, or the arm would silently run the embedded prompts.
		line, err := bench.PromptsArm(*promptsDir)
		if err != nil {
			fprintf(stderr, "sheepdog bench run: %v\n", err)
			return 1
		}
		promptsLine = line
		cfg.Prompts.Dir = *promptsDir
	}
	scs, err := loadBenchScenarios(*scen, *sims, *filter)
	if err != nil {
		fprintf(stderr, "sheepdog bench run: %v\n", err)
		return 1
	}
	syn, _, err := common.synths(cfg, stderr)
	if err != nil {
		fprintf(stderr, "sheepdog bench run: %v\n", err)
		return 1
	}
	jk, jmod := judgeChoice(*judge, *judgeModel)
	setup := map[string]string{
		"tier":  "2 (synthetic speech -> phone emulator -> scratch daemon: real voice model, real orchestrator, mock herdr scripted from the eval sim worlds)",
		"voice": cfg.Gemini.Model + " (backend " + cfg.Gemini.Backend + ")", "brain": orDefaultStr(*brainProvider, "deepseek") + " " + orDefaultStr(*brainModel, "deepseek-flash") + " (failover: the other providers with keys)",
		"tts": syn.ID(), "simulated CEO": *simuser + " " + orDefaultStr(*simuserModel, eval.DefaultVertexModel), "judge": jk + " " + judgeModelID(jk, jmod),
		"ports": *portsFlag, "parallel": fmt.Sprint(len(ports)), "personas": orDefaultStr(*personasFlag, "each scenario's own"), "budget_usd": fmt.Sprint(*budget), "scenarios": *scen + filterNote(*filter),
	}
	if promptsLine != "" {
		setup["prompts_dir"] = promptsLine
	}
	if *repeatStart != 1 {
		setup["repeat_start"] = fmt.Sprint(*repeatStart)
	}
	if m, err := bench.LoadManifest(*manifest); err == nil {
		if probs := m.Check(scs); len(probs) > 0 {
			setup["openings"] = fmt.Sprintf("%d stale or missing in the manifest", len(probs))
		} else {
			setup["openings"] = "pinned by " + *manifest
		}
	}
	dir, cleanup, err := common.scratchDir()
	if err != nil {
		fprintf(stderr, "sheepdog bench run: %v\n", err)
		return 1
	}
	defer cleanup()
	ropts := bench.RunOptions{Config: cfg, Scratch: dir, FixtureDir: *fixtures, Synth: syn, Out: *out, SaveAudio: *saveAudio, BrainProvider: *brainProvider, BrainModel: *brainModel, Personas: personas}
	sem := make(chan struct{}, 4) // one limit for every judge and simulated-user call (#94)
	vx := judgeVertex{key: cfg.Gemini.Vertex.APIKey, project: cfg.Gemini.Vertex.Project}
	if *simuser != eval.BackendFake {
		um, uid, err := newJudgeModel(*simuser, *simuserModel, vx, sem, nil)
		if err != nil {
			fprintf(stderr, "sheepdog bench run: simulated user: %v\n", err)
			return 1
		}
		ropts.NewSimUser = func(m *eval.Meter) eval.SimUser {
			return &eval.LLMSimUser{Model: eval.Metered(um, m, "simuser"), ModelID: uid}
		}
	}
	if jk != eval.BackendFake {
		jm, jid, err := newJudgeModel(jk, jmod, vx, sem, nil)
		if err != nil {
			fprintf(stderr, "sheepdog bench run: judge: %v\n", err)
			return 1
		}
		ropts.NewJudge = func(m *eval.Meter) eval.Judge { return newLLMJudge(jm, jid, jk, m) }
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fprintf(stderr, "sheepdog bench run: %v\n", err)
		return 1
	}
	started := time.Now()
	total := len(scs) * *repeat
	n := 0
	var mu sync.Mutex
	spendLog, _ := os.OpenFile(filepath.Join(*out, "spend.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	runs, meter := bench.RunCampaign(ctx, scs, bench.CampaignOptions{Run: ropts, Ports: ports, Repeat: *repeat, RepeatStart: *repeatStart, BudgetUSD: *budget, Done: func(r bench.Run, spent float64) {
		mu.Lock()
		defer mu.Unlock()
		n++
		line := fmt.Sprintf("%s [%d/%d] %s r%d (:%d): %s (%s, %s) %d turns %.0fs ≈ $%.3f, total ≈ $%.2f", time.Now().Format("15:04:05"), n, total, r.Scenario, r.Repeat, r.Port, r.Status, r.EndReason, eval.Primary(r.Failures), r.Turns, float64(r.DurationMS)/1000, r.CostUSD, spent)
		fprintln(stderr, line)
		if spendLog != nil {
			_, _ = fmt.Fprintln(spendLog, line)
		}
	}})
	if spendLog != nil {
		_ = spendLog.Close()
	}
	rep := bench.NewReport(started, setup, *repeat, runs, meter.Total(), scs)
	rep.SetNorthStar(runs, scs, filepath.Join(*out, "events"))
	if err := rep.WriteJSON(filepath.Join(*out, "report.json")); err != nil {
		fprintf(stderr, "sheepdog bench run: %v\n", err)
		return 1
	}
	f, err := os.Create(filepath.Join(*out, "report.md"))
	if err != nil {
		fprintf(stderr, "sheepdog bench run: %v\n", err)
		return 1
	}
	rep.WriteMarkdown(f, 40)
	_ = f.Close()
	rep.WriteMarkdown(stdout, 10)
	fprintf(stderr, "reports: %s, %s\n", filepath.Join(*out, "report.json"), filepath.Join(*out, "report.md"))
	return 0
}

func orDefaultStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func runBenchReport(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bench report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "a campaign's output directory (with runs/)")
	out := fs.String("out", "", "write report.json and report.md here (default: --from)")
	scen := fs.String("scenarios", defaultBenchScenarios, "scenario files")
	sims := fs.String("sim", defaultBenchSims, "eval sim files (from_sim)")
	rescoreOrch := fs.Bool("rescore-orchestrator", false, "ask the workday runs' content items (answered, news, said_vs_done, coherence) of the orchestrator's own text too (judge calls only; rewrites runs/*.json)")
	rescore := fs.Bool("rescore-explain", false, "score the explain scenarios' runs again from their records and events (judge calls only; rewrites runs/*.json)")
	judgeKind := fs.String("judge", "", "with --rescore-explain or --rescore-orchestrator: judge backend (default claude; SHEEPDOG_JUDGE overrides)")
	judgeModel := fs.String("judge-model", "", "with --rescore-explain or --rescore-orchestrator: judge model (default sonnet for claude, "+eval.DefaultVertexModel+" for vertex)")
	configPath := fs.String("config", "", "with --rescore-explain or --rescore-orchestrator: config file")
	envFile := fs.String("env-file", "", "with --rescore-explain or --rescore-orchestrator: load KEY=VALUE lines first")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *from == "" {
		fprintln(stderr, "sheepdog bench report: --from is required")
		return 2
	}
	if *out == "" {
		*out = *from
	}
	runs, err := bench.LoadRuns(*from)
	if err != nil || len(runs) == 0 {
		fprintf(stderr, "sheepdog bench report: no runs under %s (%v)\n", *from, err)
		return 1
	}
	scs, err := bench.LoadScenarios(*scen, *sims)
	if err != nil {
		fprintf(stderr, "sheepdog bench report: %v\n", err)
		return 1
	}
	if *rescore || *rescoreOrch {
		if code := rescoreRuns(ctx, *from, runs, scs, *configPath, *envFile, *judgeKind, *judgeModel, *rescore, *rescoreOrch, stderr); code != 0 {
			return code
		}
	}
	var prev bench.Report
	if b, err := os.ReadFile(filepath.Join(*from, "report.json")); err == nil {
		_ = json.Unmarshal(b, &prev)
	}
	started, repeat := prev.Started, prev.Repeat
	if started.IsZero() {
		started = time.Now()
	}
	for _, r := range runs {
		repeat = max(repeat, r.Repeat)
	}
	meter := bench.NewSpendMeter("")
	for _, r := range runs {
		for _, l := range r.Spend.Lines {
			meter.Meter.Add(l.Role, l.Model, l.Usage)
		}
		meter.Audio(int64(r.Spend.LiveInMin*60000), int64(r.Spend.LiveOutMin*60000))
	}
	rep := bench.NewReport(started, prev.Setup, repeat, runs, meter.Total(), scs)
	rep.SetNorthStar(runs, scs, filepath.Join(*from, "events"))
	if prev.DurationS > 0 {
		rep.DurationS = prev.DurationS
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fprintf(stderr, "sheepdog bench report: %v\n", err)
		return 1
	}
	if err := rep.WriteJSON(filepath.Join(*out, "report.json")); err != nil {
		fprintf(stderr, "sheepdog bench report: %v\n", err)
		return 1
	}
	f, err := os.Create(filepath.Join(*out, "report.md"))
	if err != nil {
		fprintf(stderr, "sheepdog bench report: %v\n", err)
		return 1
	}
	rep.WriteMarkdown(f, 40)
	_ = f.Close()
	fprintf(stdout, "%d runs: %s\n", len(runs), filepath.Join(*out, "report.md"))
	return 0
}

// rescoreRuns scores the explain runs again (explain) and asks the
// workday runs' content items of the orchestrator's text (orch) with the
// Vertex judge, and rewrites their records; the report is then rebuilt
// from them.
func rescoreRuns(ctx context.Context, dir string, runs []bench.Run, scs []bench.Scenario, configPath, envFile, judgeKind, judgeModel string, explain, orch bool, stderr io.Writer) int {
	if code, ok := loadServeEnvFile(envFile, stderr); !ok || code != 0 {
		return 1
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fprintf(stderr, "sheepdog bench report: %v\n", err)
		return 1
	}
	jk, jmod := judgeChoice(judgeKind, judgeModel)
	sem := make(chan struct{}, 4)
	m, id, err := newJudgeModel(jk, jmod, judgeVertex{key: cfg.Gemini.Vertex.APIKey, project: cfg.Gemini.Vertex.Project}, sem, nil)
	if err == nil && m == nil {
		err = fmt.Errorf("judge %q cannot rescore", jk)
	}
	if err != nil {
		fprintf(stderr, "sheepdog bench report: judge: %v\n", err)
		return 1
	}
	byID := map[string]bench.Scenario{}
	for _, s := range scs {
		byID[s.ID] = s
	}
	meter := eval.NewMeter()
	judge := newLLMJudge(m, id, jk, meter)
	n := 0
	for i := range runs {
		r := &runs[i]
		sc, ok := byID[r.Scenario]
		wantExplain, wantOrch := explain && sc.Explain != nil, orch && sc.Workday != nil
		if !ok || (!wantExplain && !wantOrch) {
			continue
		}
		evs, err := bench.LoadEvents(filepath.Join(dir, "events", fmt.Sprintf("%s.r%d.jsonl", r.Scenario, r.Repeat)))
		if err != nil {
			fprintf(stderr, "sheepdog bench report: %s r%d: %v\n", r.Scenario, r.Repeat, err)
			continue
		}
		if wantExplain {
			bench.RescoreExplain(ctx, judge, sc, r, evs)
		}
		if wantOrch {
			if err := bench.RescoreOrchestrator(ctx, judge, sc, r, evs); err != nil {
				fprintf(stderr, "sheepdog bench report: orchestrator: %v\n", err)
				continue
			}
		}
		b, _ := json.MarshalIndent(r, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, "runs", fmt.Sprintf("%s.r%d.json", r.Scenario, r.Repeat)), b, 0o644); err != nil {
			fprintf(stderr, "sheepdog bench report: %v\n", err)
			return 1
		}
		n++
	}
	fprintf(stderr, "rescored %d runs, judge ≈ $%.3f\n", n, meter.Total())
	return 0
}
