package factory

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
	"github.com/kccarlos/herdr-sheepdog/internal/factory/world"
)

func (e *Engine) loadProjectState(project string) (flow.State, error) {
	if project == "" || project == "." || project == ".." || strings.ContainsAny(project, `/\`) {
		return flow.State{}, ErrProjectNotFound
	}
	s, err := LoadState(e.Paths.State(project))
	if os.IsNotExist(err) {
		err = ErrProjectNotFound
	}
	return s, err
}

func (e *Engine) decorateModelRows(rows []flow.SettingRow) []flow.SettingRow {
	e.probeMu.Lock() // not e.mu: a pass holds that for a long time
	probes := maps.Clone(e.cliProbes)
	e.probeMu.Unlock()
	for i := range rows {
		role, ok := strings.CutPrefix(rows[i].Name, "models.")
		for _, cli := range []string{"claude", world.CodexCLI, world.AgyCLI} {
			if ok && launchCapability(role)(flow.Candidate{CLI: cli}).Why == "" {
				rows[i].CLIs = append(rows[i].CLIs, cli)
				if p := probes[cli]; p.known && p.facts.Models != nil {
					if rows[i].Models == nil {
						rows[i].Models = map[string][]string{}
					}
					rows[i].Models[cli] = slices.Sorted(maps.Keys(p.facts.Models))
				}
			}
		}
	}
	return rows
}

// SettingRows returns the settings table for project, or DefaultSettings().Rows() when project is empty (M4).
func (e *Engine) SettingRows(project string) ([]flow.SettingRow, error) {
	if project = strings.TrimSpace(project); project == "" {
		return e.decorateModelRows(flow.DefaultSettings().Rows()), nil
	}
	s, err := e.loadProjectState(project)
	if err != nil {
		return nil, err
	}
	return e.decorateModelRows(s.Settings.Rows()), nil
}

// ProposeSetting opens a setting's card for a paired session (SE1–SE6, SE13).
func (e *Engine) ProposeSetting(project, name, value, deviceID string) (flow.Ask, error) {
	deviceID = strings.TrimSpace(deviceID)
	if !proofSourceOK(ProofInputTap, deviceID) {
		return flow.Ask{}, e.refuse("", "proof_required", "Changing a setting requires a paired device or browser session.")
	}
	return e.proposeSetting(project, name, value, "engine", map[string]any{"device_id": deviceID}, "")
}

// ProposeSettingFromTerminal opens a setting's card for a terminal with no run's
// token. That is no proof of the owner, so the log says "terminal".
func (e *Engine) ProposeSettingFromTerminal(project string, args json.RawMessage) error {
	return e.proposeSettingReport(project, "terminal", args)
}

func (e *Engine) proposeSettingReport(project, by string, args json.RawMessage) error {
	var req struct{ Name, Value, Why string }
	if decodeStrict(args, &req) != nil {
		return e.refuse(project, "invalid_report", "A setting proposal must carry name, value and why.")
	}
	why, err := e.cleanWhy(project, req.Why, "setting proposal", "--why")
	if err == nil {
		_, err = e.proposeSetting(project, req.Name, req.Value, by, map[string]any{"why": why}, fmt.Sprintf(" (%s: %s)", by, why))
	}
	return err
}

// proposeSetting opens an engine-written rule ask with Set{Name, Value, Was}. It
// saves nothing: only the owner's proven answer does (answerAskLocked).
func (e *Engine) proposeSetting(project, name, value, by string, input map[string]any, note string) (flow.Ask, error) {
	project, name, value = strings.TrimSpace(project), strings.TrimSpace(name), strings.TrimSpace(value)
	var probed flow.ResolveFacts
	var probedCLIs []string
	role, isModels := strings.CutPrefix(name, "models.")
	if isModels {
		if sPre, sErr := e.loadProjectState(project); sErr == nil {
			if nextPre, wErr := sPre.Settings.With(name, value); wErr == nil {
				bRows, aRows := sPre.Settings.Rows(), nextPre.Rows()
				if idx := slices.IndexFunc(bRows, func(r flow.SettingRow) bool { return r.Name == name }); idx >= 0 && aRows[idx].Value != bRows[idx].Value {
					cands, _ := flow.ParseCandidates(aRows[idx].Value)
					for _, c := range cands {
						if launchCapability(role)(c).Why == "" && !slices.Contains(probedCLIs, c.CLI) {
							probedCLIs = append(probedCLIs, c.CLI)
						}
					}
				}
			}
		}
		if len(probedCLIs) > 0 && e.probeLaunch != nil {
			probed = e.probeLaunch(context.Background(), probedCLIs)
		} else if len(probedCLIs) > 0 && e.HC != nil && e.HC.Socket != "" {
			probed = probeResolveFacts(context.Background(), probedCLIs, hcExecRunner(e.HC.Socket))
		} else {
			probedCLIs = nil
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.probeMu.Lock()
	if len(probedCLIs) > 0 && e.cliProbes == nil {
		e.cliProbes = map[string]cachedCLIProbe{}
	}
	for _, cli := range probedCLIs {
		f, known := probed.CLIs[cli]
		e.cliProbes[cli] = cachedCLIProbe{at: e.now(), facts: f, known: known}
	}
	e.probeMu.Unlock()
	s, err := e.loadProjectState(project)
	if errors.Is(err, ErrProjectNotFound) {
		return flow.Ask{}, e.refuse("", "not_found", fmt.Sprintf("No project %q exists.", project))
	} else if err == nil {
		err = e.freshLocked(project, s)
	}
	if err != nil {
		return flow.Ask{}, err
	}
	before := s.Settings.Rows()
	idx := slices.IndexFunc(before, func(r flow.SettingRow) bool { return r.Name == name })
	if idx < 0 {
		return flow.Ask{}, e.refuse(project, "unknown_setting", fmt.Sprintf("Unknown setting %q.", name))
	}
	next, err := s.Settings.With(name, value)
	if err != nil {
		return flow.Ask{}, e.refuse(project, "out_of_range", err.Error())
	}
	after := next.Rows()[idx]
	if after.Value == before[idx].Value {
		return flow.Ask{}, e.refuse(project, "unchanged", fmt.Sprintf("%s is already %s", after.Label, flow.SettingValue(name, cmp.Or(after.Value, "empty"))))
	}
	if isModels && after.Value != "" {
		cands, _ := flow.ParseCandidates(after.Value)
		for _, c := range cands {
			if r := launchCapability(role)(c); r.Why != "" {
				return flow.Ask{}, e.refuse(project, "not_launchable", fmt.Sprintf("%s: cannot use %s yet", after.Label, c.CLI))
			} else if cf, ok := probed.CLIs[c.CLI]; ok && (!cf.Installed || !cf.SignedIn) {
				return flow.Ask{}, e.refuse(project, "not_launchable", c.CLI+map[bool]string{true: " is not signed in", false: " is not installed"}[cf.Installed], cliAuthFix(c.CLI, cf.Installed))
			} else if ok && len(cf.Models) > 0 && !cf.Models[c.Model] {
				return flow.Ask{}, e.refuse(project, "not_launchable", fmt.Sprintf("%s does not offer %s. It offers: %s.", c.CLI, c.Model, strings.Join(slices.Sorted(maps.Keys(cf.Models)), ", ")))
			}
		}
	}
	chg := flow.SettingChange{Name: name, Value: after.Value, Was: before[idx].Value}
	question := flow.RuleQuestion(chg)
	if utf8.RuneCountInString(question) > flow.MaxAskQuestionLen { // a cut one would hide what Save saves
		return flow.Ask{}, e.refuse(project, "out_of_range", fmt.Sprintf("%s: this is too long to show in full on the card that confirms it. Make it shorter.", after.Label))
	}
	now, cancelled := e.now(), []string(nil)
	for ai, a := range s.Asks {
		if a.Status == flow.AskStatusOpen && a.Set != nil && a.Set.Name == name {
			if *a.Set == chg {
				return flow.Ask{}, e.refuse(project, "unchanged", fmt.Sprintf("%s %s is already on a card, waiting for the owner's answer.", after.Label, flow.SettingValue(name, cmp.Or(after.Value, "empty"))))
			}
			s.Asks[ai], _, _ = flow.StepAsk(a, flow.AskEvent{Kind: flow.EvAskCancel}, now)
			cancelled = append(cancelled, a.ID)
		}
	}
	ask, row, dec, code, why := e.openEngineAskLocked(project, &s, flow.Ask{Kind: flow.KindRule, Question: question, Options: []string{flow.RuleOptionSave, flow.RuleOptionKeep}, Recommend: flow.RuleOptionSave, AskedBy: "engine", Set: &chg})
	if code != "" {
		return flow.Ask{}, e.refuse(project, code, why)
	}
	maps.Copy(input, map[string]any{"verb": "set", "id": ask.ID, "name": chg.Name, "value": chg.Value, "was": chg.Was})
	if err := e.commitLocked(project, &s, LogLine{By: by, Input: input, Rule: row, Asked: dec.Asked, Decision: "ask opened: " + ask.ID, Why: ask.Question + note}); err != nil {
		return flow.Ask{}, err
	}
	for _, cid := range cancelled {
		e.notifyChangeLocked(project, s.Seq, Change{Kind: flow.EvAskCancel, AskID: cid})
	}
	e.notifyChangeLocked(project, s.Seq, Change{Kind: flow.EvAskOpen, AskID: ask.ID})
	return ask, nil
}
