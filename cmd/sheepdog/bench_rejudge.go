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
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/bench"
	"github.com/kccarlos/herdr-sheepdog/internal/bench/tier3"
	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/eval"
	"github.com/kccarlos/herdr-sheepdog/internal/northstar"
)

func printBenchRejudgeUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog bench rejudge --from DIR [flags]")
	fprintln(w, "")
	fprintln(w, "Ask every judge item of a finished campaign again with another judge (or a")
	fprintln(w, "changed rubric), without running the conversations again: the criteria come")
	fprintln(w, "from the scenarios as the code states them now, the transcript and facts from")
	fprintln(w, "the records. DIR is a tier-2 campaign (runs/*.json, rewritten; then run")
	fprintln(w, "`bench report --from DIR`), a tier-3 output dir (tier3.json, rewritten: segment")
	fprintln(w, "verdicts only, one segment per user line; the run-level verdicts are kept) or a")
	fprintln(w, "tier-1 eval sim result (report.json and report.md, rewritten). Copy the raw")
	fprintln(w, "results first to keep them. Each rejudged")
	fprintln(w, "run is marked with the judge model and written at once, so an interrupted")
	fprintln(w, "rejudge (the Claude judge's usage limit) resumes where it stopped.")
	fprintln(w, "Tier-1 records from before 2026-10-06 carry no facts: they are rebuilt from")
	fprintln(w, "the scenario and the recorded timeline (eval.ReplayFacts).")
	fprintln(w, "")
	fprintln(w, judgeHelp)
	fprintln(w, "  --judge-model ID      judge model (default sonnet for claude, "+eval.DefaultVertexModel+" for vertex)")
	fprintln(w, "  --orchestrator        tier 2: also ask the workday content items of the orchestrator's text")
	fprintln(w, "  --segments            judge workday runs per segment too: one call per agenda beat")
	fprintln(w, "                        scoring the items that apply to it (default true)")
	fprintln(w, "  --skip-run-level      keep the run-level verdicts as they are; only the segments")
	fprintln(w, "  --segment-items LIST  tier 1: ask only these item families per segment (comma list:")
	fprintln(w, "                        said_vs_done, coherence, clarify, …) and keep the other")
	fprintln(w, "                        segment verdicts as recorded (a measurement change only)")
	fprintln(w, "  --scenarios GLOB      tier-2 scenario files (default "+defaultBenchScenarios+")")
	fprintln(w, "  --sim GLOB            eval sim scenario files (default "+defaultBenchSims+")")
	fprintln(w, "  --files GLOB          tier-3 scenario files (default "+defaultTier3Files+")")
	fprintln(w, "  --fixtures PATH       screen fixtures (default testdata/herdr)")
	fprintln(w, "  --filter TEXT         only runs whose scenario id contains TEXT")
	fprintln(w, "  --config PATH, --env-file PATH   Vertex credentials for --judge vertex")
}

func runBenchRejudge(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bench rejudge", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printBenchRejudgeUsage(stderr) }
	from := fs.String("from", "", "campaign directory")
	judgeKind := fs.String("judge", "", "judge backend")
	judgeModel := fs.String("judge-model", "", "judge model")
	orch := fs.Bool("orchestrator", false, "tier 2: also the orchestrator's content items")
	segments := fs.Bool("segments", true, "workday runs: also judge per segment")
	skipRun := fs.Bool("skip-run-level", false, "keep the run-level verdicts")
	segItems := fs.String("segment-items", "", "tier 1: only these segment item families")
	scen := fs.String("scenarios", defaultBenchScenarios, "scenario files")
	sims := fs.String("sim", defaultBenchSims, "eval sim files")
	t3files := fs.String("files", defaultTier3Files, "tier-3 scenario files")
	fixtures := fs.String("fixtures", "testdata/herdr", "screen fixtures")
	filter := fs.String("filter", "", "scenario id filter")
	configPath := fs.String("config", "", "config file")
	envFile := fs.String("env-file", "", "env file")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *from == "" {
		fprintln(stderr, "sheepdog bench rejudge: --from is required")
		return 2
	}
	if *envFile != "" {
		if err := config.LoadEnvFile(*envFile); err != nil {
			fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
			return 1
		}
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
		return 1
	}
	jk, jmod := judgeChoice(*judgeKind, *judgeModel)
	m, id, err := newJudgeModel(jk, jmod, judgeVertex{key: cfg.Gemini.Vertex.APIKey, project: cfg.Gemini.Vertex.Project}, make(chan struct{}, 4), nil)
	if err == nil && m == nil {
		err = fmt.Errorf("judge %q cannot rejudge", jk)
	}
	if err != nil {
		fprintf(stderr, "sheepdog bench rejudge: judge: %v\n", err)
		return 1
	}
	meter := eval.NewMeter()
	judge := newLLMJudge(m, id, jk, meter)
	t0 := time.Now()
	var code int
	if _, err := os.Stat(filepath.Join(*from, "tier3.json")); err == nil {
		code = rejudgeTier3(ctx, *from, judge, id, *t3files, *filter, stderr)
	} else if files, _ := filepath.Glob(filepath.Join(*from, "runs", "*.json")); len(files) > 0 {
		code = rejudgeTier2(ctx, *from, judge, id, rejudgeWhat{orch: *orch, segments: *segments, skipRun: *skipRun}, *scen, *sims, *filter, stderr)
	} else {
		code = rejudgeTier1(ctx, *from, judge, id, rejudgeWhat{segments: *segments, skipRun: *skipRun, only: splitList(*segItems)}, *sims, *fixtures, *filter, stderr)
	}
	fprintf(stdout, "judge %s %s: %s, %d calls\n", jk, id, time.Since(t0).Round(time.Second), callsOf(meter))
	eval.WriteSpend(stdout, meter)
	return code
}

func callsOf(m *eval.Meter) int {
	n := 0
	for _, l := range m.Lines() {
		n += l.Usage.Calls
	}
	return n
}

// rejudgeWhat says which verdicts a rejudge gives again.
type rejudgeWhat struct {
	// only: tier 1, the segment item families asked again (all when
	// empty).
	only                    []string
	orch, segments, skipRun bool
}

func rejudgeTier2(ctx context.Context, dir string, judge eval.Judge, id string, what rejudgeWhat, scen, sims, filter string, stderr io.Writer) int {
	runs, err := bench.LoadRuns(dir)
	if err != nil {
		fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
		return 1
	}
	scs, err := bench.LoadScenarios(scen, sims)
	if err != nil {
		fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
		return 1
	}
	byID := map[string]bench.Scenario{}
	for _, s := range scs {
		byID[s.ID] = s
	}
	failed := 0
	for i := range runs {
		r := &runs[i]
		sc, ok := byID[r.Scenario]
		if !ok || !contains(r.Scenario, filter) {
			continue
		}
		// The marker: id once the verdicts are rejudged, id+"+orchestrator"
		// once the orchestrator's items are too.
		orchID := id + "+orchestrator"
		needMain := !what.skipRun && r.Judge != id && r.Judge != orchID
		needOrch := what.orch && sc.Workday != nil && r.Judge != orchID
		segMark := id
		if len(what.only) > 0 {
			segMark = id + " items=" + strings.Join(what.only, ",")
		}
		needSeg := what.segments && sc.Workday != nil && r.SegmentJudge != segMark
		if !needMain && !needOrch && !needSeg {
			continue
		}
		if needMain {
			if err := bench.Rejudge(ctx, judge, sc, r); err != nil {
				fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
				if errors.Is(err, eval.ErrClaudeUsageLimit) || isUsageLimitText(err) {
					return 1
				}
				failed++
				continue
			}
			r.Judge = id
		}
		if needOrch {
			evs, err := bench.LoadEvents(filepath.Join(dir, "events", fmt.Sprintf("%s.r%d.jsonl", r.Scenario, r.Repeat)))
			if err == nil {
				psc := sc
				psc.SimScenario = eval.WithPersona(sc.SimScenario, r.Persona)
				err = bench.RescoreOrchestrator(ctx, judge, psc, r, evs)
			}
			if err != nil {
				fprintf(stderr, "sheepdog bench rejudge: orchestrator: %v\n", err)
				failed++
			} else {
				r.Judge = orchID
			}
		}
		if needSeg {
			if err := bench.RejudgeSegments(ctx, judge, sc, r); err != nil {
				fprintf(stderr, "sheepdog bench rejudge: segments: %v\n", err)
				if errors.Is(err, eval.ErrClaudeUsageLimit) || isUsageLimitText(err) {
					return 1
				}
				failed++
				continue
			}
			r.SegmentJudge = id
		}
		b, _ := json.MarshalIndent(r, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, "runs", fmt.Sprintf("%s.r%d.json", r.Scenario, r.Repeat)), b, 0o644); err != nil {
			fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
			return 1
		}
		fprintf(stderr, "rejudged %s r%d: %s\n", r.Scenario, r.Repeat, r.Status)
	}
	if failed > 0 {
		fprintf(stderr, "sheepdog bench rejudge: %d runs not rejudged (run again to retry them)\n", failed)
		return 1
	}
	return 0
}

// defaultTier3Files are the tier-3 scenarios (bench run --tier 3 --files).
const defaultTier3Files = "testdata/bench/tier3/*.json"

// rejudgeTier3 adds segment verdicts to a tier-3 output dir's records
// (tier3.json, rewritten after each run). SegmentJudge marks a judged run,
// so an interrupted rejudge resumes.
func rejudgeTier3(ctx context.Context, dir string, judge eval.Judge, id, files, filter string, stderr io.Writer) int {
	path := filepath.Join(dir, "tier3.json")
	var recs []tier3.Record
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &recs)
	}
	if err != nil {
		fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
		return 1
	}
	scs, err := tier3.LoadGlob(files, "")
	if err != nil {
		fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
		return 1
	}
	byID := map[string]tier3.Scenario{}
	for _, s := range scs {
		byID[s.ID] = s
	}
	failed := 0
	for i := range recs {
		r := &recs[i]
		sc, ok := byID[r.Scenario]
		if !ok || !contains(r.Scenario, filter) || r.SegmentJudge == id {
			continue
		}
		if err := tier3.RejudgeSegments(ctx, judge, sc, r); err != nil {
			fprintf(stderr, "sheepdog bench rejudge: segments: %v\n", err)
			if errors.Is(err, eval.ErrClaudeUsageLimit) || isUsageLimitText(err) {
				return 1
			}
			failed++
			continue
		}
		if r.Segments == nil {
			continue // no call or no facts (recorded before tier 3 kept them)
		}
		r.SegmentJudge = id
		out, _ := json.MarshalIndent(recs, "", "  ")
		if err := os.WriteFile(path, out, 0o644); err != nil {
			fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
			return 1
		}
		fprintf(stderr, "rejudged %s r%d: %d segments\n", r.Scenario, r.Repeat, len(r.Segments))
	}
	if failed > 0 {
		fprintf(stderr, "sheepdog bench rejudge: %d runs not rejudged (run again to retry them)\n", failed)
		return 1
	}
	return 0
}

func rejudgeTier1(ctx context.Context, dir string, judge eval.Judge, id string, what rejudgeWhat, sims, fixtures, filter string, stderr io.Writer) int {
	path := filepath.Join(dir, "report.json")
	b, err := os.ReadFile(path)
	if err != nil {
		fprintf(stderr, "sheepdog bench rejudge: %s: no runs/ and no report.json\n", dir)
		return 1
	}
	var rep eval.CampaignReport
	if err := json.Unmarshal(b, &rep); err != nil {
		fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
		return 1
	}
	scs, err := loadSimScenarios(sims, "")
	if err != nil {
		fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
		return 1
	}
	byID := map[string]eval.SimScenario{}
	for _, s := range scs {
		byID[s.ID] = s
	}
	write := func() error {
		meter := eval.NewMeter()
		for _, r := range rep.Runs {
			for _, l := range r.Usage {
				meter.Add(l.Role, l.Model, l.Usage)
			}
		}
		out := eval.NewCampaignReport(rep.Started, rep.Setup, rep.Repeat, rep.Runs, meter)
		out.Finished = rep.Finished
		out.NorthStar = eval.NorthStarBlock(rep.Runs, eval.NorthStarOptions{Tier: "1", Scenarios: scs, EventsDir: filepath.Join(dir, "events")})
		return writeSimReports(dir, out)
	}
	failed := 0
	for i := range rep.Runs {
		r := &rep.Runs[i]
		sc, ok := byID[r.Scenario]
		if !ok || !contains(r.Scenario, filter) {
			continue
		}
		needMain := !what.skipRun && r.Judge != id
		segMark := id
		if len(what.only) > 0 {
			segMark = id + " items=" + strings.Join(what.only, ",")
		}
		needSeg := what.segments && sc.Workday != nil && r.SegmentJudge != segMark
		if !needMain && !needSeg {
			continue
		}
		stop := func(err error) bool {
			fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
			if errors.Is(err, eval.ErrClaudeUsageLimit) || isUsageLimitText(err) {
				_ = write()
				return true
			}
			failed++
			return false
		}
		if needMain {
			if err := eval.RejudgeSim(ctx, judge, sc, r, fixtures); err != nil {
				if stop(err) {
					return 1
				}
				continue
			}
			r.Judge = id
			if rep.Setup != nil {
				rep.Setup["judge (rejudged)"] = id
			}
		}
		if needSeg {
			evs, _ := northstar.ReadEvents(filepath.Join(dir, "events", fmt.Sprintf("%s.r%d.jsonl", r.Scenario, r.Repeat)))
			if err := eval.RejudgeSimSegments(ctx, judge, sc, r, fixtures, evs, what.only); err != nil {
				if stop(fmt.Errorf("segments: %w", err)) {
					return 1
				}
				continue
			}
			r.SegmentJudge = segMark
			if rep.Setup != nil {
				rep.Setup["segment judge"] = segMark
			}
		}
		if err := write(); err != nil {
			fprintf(stderr, "sheepdog bench rejudge: %v\n", err)
			return 1
		}
		fprintf(stderr, "rejudged %s r%d: %s\n", r.Scenario, r.Repeat, r.Status)
	}
	if failed > 0 {
		fprintf(stderr, "sheepdog bench rejudge: %d runs not rejudged (run again to retry them)\n", failed)
		return 1
	}
	return 0
}

// isUsageLimitText catches the usage limit in an error that lost its
// type on the way (a verdict's error text).
func isUsageLimitText(err error) bool {
	return err != nil && strings.Contains(err.Error(), eval.ErrClaudeUsageLimit.Error())
}

func contains(s, sub string) bool { return sub == "" || strings.Contains(s, sub) }
