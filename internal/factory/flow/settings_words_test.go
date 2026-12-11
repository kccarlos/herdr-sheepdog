package flow

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// wordRow is a row as the app and web read it: the wire names, so the test
// also pins the json keys "help" and "group".
type wordRow struct {
	Name, Label, Help, Group, Unit string
	Top                            bool
}

func wordRows(t *testing.T, s Settings) []wordRow {
	t.Helper()
	raw, err := json.Marshal(s.Rows())
	if err != nil {
		t.Fatal(err)
	}
	var rows []wordRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestSettingRowsHaveWords fails for a row added without a plain name,
// an explanation and a known group (factory-ui.md section 5, PR 1).
func TestSettingRowsHaveWords(t *testing.T) {
	groups := map[string]int{}
	known := []string{"main", "Task size", "Reviews", "Time, tests and disk"}
	for _, h := range []string{"Agents", "Reviews", "The coordinator", "Quota", "Retries and cleanup"} {
		known = append(known, "Engine: "+h)
	}
	unit := regexp.MustCompile(`(?i)\d|%|\b(minutes?|seconds|percent)\b`) // "Second look" is a name
	labels := map[string]string{}
	for _, r := range wordRows(t, DefaultSettings()) {
		if r.Label == "" || strings.Contains(r.Label, "_") || unit.MatchString(r.Label) || r.Label[0] < 'A' || r.Label[0] > 'Z' {
			t.Errorf("%s: name %q must be plain words, capitalised, with no code name or unit", r.Name, r.Label)
		}
		if other, dup := labels[r.Label]; dup {
			t.Errorf("%s and %s share the name %q", r.Name, other, r.Label)
		}
		labels[r.Label] = r.Name
		if len(r.Help) < 40 || !strings.HasSuffix(r.Help, ".") || strings.Contains(r.Help, "_") {
			t.Errorf("%s: help %q must be a sentence with no code name", r.Name, r.Help)
		}
		if !slices.Contains(known, r.Group) {
			t.Errorf("%s: group %q is not a known group", r.Name, r.Group)
		}
		if want := regexp.MustCompile(`(?:_(minutes|seconds|percent))?$`).FindStringSubmatch(r.Name)[1]; r.Unit != want {
			t.Errorf("%s: unit = %q, want %q (its name shows none)", r.Name, r.Unit, want)
		}
		groups[strings.SplitN(r.Group, ":", 2)[0]]++
	}
	if want := map[string]int{"main": 8, "Task size": 4, "Reviews": 3, "Time, tests and disk": 7, "Engine": 22}; !maps.Equal(groups, want) {
		t.Errorf("rows per group = %v, want %v", groups, want)
	}
}

// TestSettingWordsDoNotDependOnValuesAndTopIsUnchanged: the words are fixed,
// and "top" (the web's New project form) stays max_running and the five model rows.
func TestSettingWordsDoNotDependOnValuesAndTopIsUnchanged(t *testing.T) {
	s, err := DefaultSettings().With("models.worker", "agy/gemini-4-neon/medium")
	if err != nil {
		t.Fatal(err)
	}
	s.MaxRunning, s.SecondReviewer = 9, "codex"
	got, def := wordRows(t, s), wordRows(t, DefaultSettings())
	if !slices.Equal(got, def) {
		t.Errorf("words changed with the values:\n got %+v\nwant %+v", got, def)
	}
	var top []string
	for _, r := range def {
		if r.Top {
			top = append(top, r.Name)
		}
	}
	want := []string{"models.coordinator", "models.worker", "models.reviewer", "models.retro", "models.plan_reviewer", "max_running"}
	if slices.Sort(top); !slices.Equal(top, slices.Sorted(slices.Values(want))) {
		t.Errorf("top rows = %v, want %v", top, want)
	}
}

// TestSettingsChangedKeepsCodeNames: the facts sent to the coordinator keep
// the code names, so no prompt changes (factory-ui.md section 5).
func TestSettingsChangedKeepsCodeNames(t *testing.T) {
	s := DefaultSettings()
	s.MaxRunning = 6
	if got := s.Changed(); !slices.Equal(got, []string{"max_running 6"}) {
		t.Errorf("Changed() = %v, want [max_running 6]", got)
	}
	if got, want := RuleQuestion(SettingChange{Name: "max_running", Value: "6", Was: "5"}), "This project: Tasks at once 6 (now 5). Save?"; got != want {
		t.Errorf("RuleQuestion = %q, want %q", got, want)
	}
}

// TestSettingValuesSayTheirUnit: the read-back and the refusals have no
// explanation beside them, so they say the unit the name leaves out.
func TestSettingValuesSayTheirUnit(t *testing.T) {
	for _, c := range []struct{ name, value, was, want string }{
		{"quiet_minutes", "30", "20", "This project: Silent agent 30 minutes (now 20 minutes). Save?"},
		{"sweep_minutes", "1", "5", "This project: Cleanup 1 minute (now 5 minutes). Save?"},
		{"idle_grace_seconds", "30", "20", "This project: Pause before moving on 30 seconds (now 20 seconds). Save?"},
		{"pool_floor_percent", "50", "1", "This project: Quota to keep 50 percent (now 1 percent). Save?"},
		{"dispatch_workflow", "ci.yml", "", "This project: Tests to start ci.yml (now empty). Save?"},
	} {
		if got := RuleQuestion(SettingChange{Name: c.name, Value: c.value, Was: c.was}); got != c.want {
			t.Errorf("RuleQuestion(%s) = %q, want %q", c.name, got, c.want)
		}
	}
	for value, want := range map[string]string{"999": "Silent agent 999: allowed 5–120 minutes", "x": "Silent agent \"x\": allowed 5–120 minutes"} {
		if _, err := DefaultSettings().With("quiet_minutes", value); err == nil || err.Error() != want {
			t.Errorf("With(quiet_minutes, %s) = %v, want %q", value, err, want)
		}
	}
}

// TestSettingRowWithoutWordsGoesLast: it must not head the main settings.
func TestSettingRowWithoutWordsGoesLast(t *testing.T) {
	all := settingWords
	t.Cleanup(func() { settingWords = all })
	settingWords = all[1:]
	rows := DefaultSettings().Rows()
	if r := rows[len(rows)-1]; r.Name != all[0].name || r.Label != r.Name {
		t.Errorf("last row = %+v, want %s under its key", r, all[0].name)
	}
}
