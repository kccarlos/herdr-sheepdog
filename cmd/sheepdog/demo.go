package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/app"
	"github.com/kccarlos/herdr-sheepdog/internal/bench"
	"github.com/kccarlos/herdr-sheepdog/internal/bench/world"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/demo"
)

func printDemoUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog demo [flags]")
	fprintln(w, "")
	fprintln(w, "Try sheepdog without herdr: a daemon with three scripted workers (docs finishes,")
	fprintln(w, "tests asks to run the test suite, which then fails, refactor finishes later). Open")
	fprintln(w, "the printed /voice page and answer the question on its card.")
	fprintln(w, "")
	fprintln(w, "No key is needed: without a voice key the voice and the orchestrator are off,")
	fprintln(w, "and the workers start moving when you open the page. With one (sheepdog setup")
	fprintln(w, "saves it, or GEMINI_API_KEY), press Talk and speak: the workers start moving")
	fprintln(w, "once you connect, and your configured orchestrator answers. The demo never")
	fprintln(w, "touches herdr or real agents and runs on its own port and data dir, so it is")
	fprintln(w, "safe next to a running daemon. Ctrl-C ends it.")
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --port N          port (default 7778, or the next free one)")
	fprintln(w, "  --config PATH     config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH   env file (default ./.env, else ~/.config/sheepdog/.env, as serve)")
	fprintln(w, "  --dir DIR         keep the demo's data here (default: a temp dir, removed at exit)")
	fprintln(w, "  --no-open         print the URL without opening the browser")
	fprintln(w, "  --start-now       start the workers at once, not when you connect or open the page (for recordings)")
}

// demoOpen opens a URL in the browser (tests replace it).
var demoOpen = func(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, url).Start()
}

// runDemo implements `sheepdog demo`.
func runDemo(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printDemoUsage(stderr) }
	port := fs.Int("port", 0, "port")
	configPath := fs.String("config", "", "config file")
	envFile := fs.String("env-file", "", "env file")
	dirFlag := fs.String("dir", "", "data dir")
	noOpen := fs.Bool("no-open", false, "do not open the browser")
	startNow := fs.Bool("start-now", false, "start the workers at once")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *port == 7777 {
		fprintln(stderr, "sheepdog demo: 7777 is the daemon's own port; pick another --port")
		return 2
	}
	if code, ok := loadServeEnvFile(*envFile, stderr); !ok {
		return code
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fprintf(stderr, "sheepdog demo: %v\n", err)
		return 1
	}
	voice := hasVoiceKey(cfg)
	chosenPort, err := pickDemoPort(*port, demoPorts())
	if err != nil {
		fprintf(stderr, "sheepdog demo: %v\n", err)
		return 1
	}

	dir := *dirFlag
	if dir == "" {
		if dir, err = os.MkdirTemp("", "sheepdog-demo-"); err != nil {
			fprintf(stderr, "sheepdog demo: %v\n", err)
			return 1
		}
		defer func() { _ = os.RemoveAll(dir) }()
	}
	d, err := startDemo(ctx, cfg, chosenPort, dir, stderr)
	if err != nil {
		fprintf(stderr, "sheepdog demo: %v\n", err)
		return 1
	}
	defer d.Close()

	url := d.URL + "/voice"
	if voice {
		fprintf(stdout, "sheepdog demo is running (orchestrator %s, data in %s).\n\n", cfg.Brain.Provider, dir)
		fprintf(stdout, "  Open %s, press Talk and allow the microphone.\n", url)
		fprintln(stdout, "  Three scripted workers (docs, tests, refactor) start moving once you connect:")
		fprintln(stdout, "  listen for the news, answer the approval, ask \"what's going on?\".")
	} else {
		fprintf(stdout, "sheepdog demo is running without a voice (data in %s).\n\n", dir)
		begin := "start working when it opens"
		if *startNow {
			begin = "are working"
		}
		fprintf(stdout, "  Open %s. Three scripted agents %s.\n", url, begin)
		fprintln(stdout, "  A few seconds later a card says \"tests asks\". Tap \"Yes, proceed\" on it.")
		fprintln(stdout, "  To use Sheepdog with your own agents, run sheepdog setup.")
	}
	fprintf(stdout, "  %s/debug shows what the daemon, the voice and the orchestrator do.\n\n", d.URL)
	fprintln(stdout, "Ctrl-C ends the demo.")
	if !*noOpen {
		if err := demoOpen(url); err != nil {
			fprintf(stderr, "sheepdog demo: could not open the browser (%v); open %s yourself\n", err, url)
		}
	}
	if *startNow {
		fprintln(stdout, "The workers are moving.")
		d.arm()
	} else if voice {
		if !waitForClient(ctx, d.URL) {
			return 0
		}
		fprintln(stdout, "Connected: the workers are moving.")
		d.arm()
	} else {
		select {
		case <-ctx.Done():
			return 0
		case <-d.opened:
		}
		fprintln(stdout, "The page is open: the agents are working.")
		d.arm()
	}
	<-ctx.Done()
	return 0
}

// demoRun is a running demo: the scratch daemon and its scripted world.
type demoRun struct {
	URL   string
	d     *bench.Daemon
	w     *world.World
	armed sync.Once
	// opened is closed when the page is first opened (without a voice key).
	opened chan struct{}
}

// demoPace divides the workers' times without a voice key: nobody listens
// to the news, so the question comes after 15 s and not 45.
const demoPace = 3

// demoScenario is the workers' story (tests make it quick).
var demoScenario = demo.Scenario

// startDemo starts the demo daemon on port with its data in dir (the
// workers wait for arm). Without a voice key the voice and the
// orchestrator are off.
func startDemo(ctx context.Context, cfg config.Config, port int, dir string, log io.Writer) (*demoRun, error) {
	sc, screens, err := demoScenario(dir)
	if err != nil {
		return nil, fmt.Errorf("scenario: %w", err)
	}
	o := bench.DaemonOptions{
		Config: cfg, Port: port, Dir: dir,
		BrainProvider: cfg.Brain.Provider, BrainModel: cfg.Brain.Model,
		Querier: world.Querier{Agents: sc.Agents}, Version: version, Log: log,
	}
	opened := make(chan struct{})
	if !hasVoiceKey(cfg) {
		o.Voice, o.Brain = app.VoiceOff, app.BrainOff
		o.DemoOpened = sync.OnceFunc(func() { close(opened) })
		for i := range sc.Events {
			sc.Events[i].AtMS /= demoPace
		}
	}
	d, err := bench.StartDaemon(ctx, o)
	if err != nil {
		return nil, err
	}
	w, err := world.New(sc, world.Options{BaseURL: d.URL, FixtureDir: screens})
	if err != nil {
		d.Close()
		return nil, err
	}
	if err := w.Start(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return &demoRun{URL: d.URL, d: d, w: w, opened: opened}, nil
}

// arm starts the workers' timeline (once).
func (r *demoRun) arm() { r.armed.Do(r.w.Arm) }

// Close stops the world and the daemon.
func (r *demoRun) Close() {
	r.w.Close()
	r.d.Close()
}

// hasVoiceKey says whether the demo can talk: the person did not choose "No
// voice for now", and the voice has its Gemini key (AI Studio) unless it runs
// on Vertex or GPT-Live with their own credentials.
func hasVoiceKey(cfg config.Config) bool {
	return cfg.Voice.Enabled && (cfg.Voice.Provider == "openai" && cfg.Voice.OpenAI.APIKey != "" ||
		cfg.Gemini.Backend == "vertex" || cfg.Gemini.APIKey != "")
}

// demoPorts returns the candidate ports for a demo when --port is not set.
func demoPorts() []int {
	ports := make([]int, 0, 10)
	for p := demo.DefaultPort; len(ports) < 10; p++ {
		if p != 7777 {
			ports = append(ports, p)
		}
	}
	return ports
}

// pickDemoPort validates an explicit --port (explicit > 0) or chooses the
// first free port from candidates when explicit <= 0.
func pickDemoPort(explicit int, candidates []int) (int, error) {
	if explicit > 0 {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(explicit))
		if c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond); err == nil {
			_ = c.Close()
			return 0, fmt.Errorf("%s is in use; pick another --port", addr)
		}
		return explicit, nil
	}
	for _, p := range candidates {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(p))
		if c, err := net.DialTimeout("tcp", addr, 300*time.Millisecond); err == nil {
			_ = c.Close()
			continue
		}
		return p, nil
	}
	if len(candidates) == 0 {
		return 0, errors.New("no free port for the demo")
	}
	return 0, fmt.Errorf("no free port for the demo (tried %d to %d); pass --port", candidates[0], candidates[len(candidates)-1])
}

// waitForClient waits until a browser or the app is attached to /ws, so
// the scripted workers' timeline starts with the conversation. false
// when ctx ended first.
func waitForClient(ctx context.Context, base string) bool {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
		}
		resp, err := http.Get(base + "/api/state")
		if err != nil {
			continue
		}
		var st struct {
			Voice struct {
				ClientConnected bool `json:"client_connected"`
			} `json:"voice"`
		}
		err = json.NewDecoder(resp.Body).Decode(&st)
		_ = resp.Body.Close()
		if err == nil && st.Voice.ClientConnected {
			return true
		}
	}
}
