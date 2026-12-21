package flow

import "strings"

type settingWord struct{ name, label, group, unit, help string }

// settingWords is what a person reads for each setting: its name, its group in
// the settings view ("main", a group's name, or "Engine: " and a heading),
// its unit, if its name shows none, and its explanation. Its order is the settings view's order.
var settingWords = []settingWord{
	{"max_running", "Tasks at once", "main", "",
		"How many tasks the factory works on at the same time. Higher finishes sooner but uses your quota faster; lower is slower and easier to follow."},
	{"review_rounds", "Reviews before a merge", "main", "",
		"How many times a change must pass review before it merges. Higher catches more mistakes but takes longer and uses more quota."},
	{"pool_floor_percent", "Quota to keep", "main", "percent",
		"Keeps the last part of your model quota for you. When an account has this percent left or less, no new agent starts on it, and its workers write notes and stop. Higher keeps more; lower lets the factory use more."},
	{"models.coordinator", "Coordinator models", "main", "",
		"They plan the project, hand out tasks, and decide what happens when one gets stuck. A stronger model plans better but uses more quota."},
	{"models.worker", "Worker models", "main", "",
		"They write the code and fix what reviews find. A stronger model makes fewer mistakes but uses more quota."},
	{"models.reviewer", "Reviewer models", "main", "",
		"They check every change before it merges. The model that wrote a change never reviews it, so list at least two."},
	{"models.plan_reviewer", "Plan checker models", "main", "",
		"They check a plan before work starts. Not set: Claude Opus does it, in a fresh session. Once you set Reviewer models, one of those does it, if possible not the coordinator's."},
	{"models.retro", "Second look models", "main", "",
		"They take a fresh look at a task whose reviews keep failing, and say what to change."},
	{"task_size_limit", "Largest task", "Task size", "",
		"The biggest task the coordinator may plan, in changed lines of code. Higher allows bigger tasks, which are harder to review; lower means more, smaller ones."},
	{"size_cap_factor", "Growth limit", "Task size", "",
		"How far a task may grow past its estimate. At 2, a task planned at 100 lines stops after 200, and the coordinator decides. Higher stops fewer tasks. Only for tasks that start later."},
	{"continues_per_task", "Extra chances", "Task size", "",
		"When a task stops because it grew too big, ran too long or kept failing its tests, the coordinator may let it go on this many times. At 0 it must be split, restarted or dropped. Counts from its next stop."},
	{"continue_lines", "Extra lines", "Task size", "",
		"How many more lines a task that stopped for size may add when it goes on. The fix after a second look gets the same. Higher means fewer stops but bigger changes."},
	{"max_rounds", "Most reviews per try", "Reviews", "",
		"How many reviews one try at a task may have. If the last one fails, the task stops and the coordinator decides. Higher keeps trying; lower gives up sooner."},
	{"plan_review_rounds", "Check the plan", "Reviews", "",
		"1: a model checks new tasks before work starts, if one can run. 0: work starts at once."},
	{"retros_per_task", "Second looks per task", "Reviews", "",
		"When a task's reviews keep failing, a model can take a fresh look at what goes wrong. This is how many looks a task gets. The fix it asks for is checked too, even after the last look; that check uses one up. 0 turns it off."},
	{"build_hours", "Hours per try", "Time, tests and disk", "",
		"How many hours a worker may work on one try before the task stops and the coordinator decides. Higher suits long tasks; lower catches a stuck one sooner."},
	{"ci_fails_per_hour", "Failed tests per hour", "Time, tests and disk", "",
		"GitHub runs a project's tests on each change. When this many of a task's commits fail them within an hour, the task stops and the coordinator decides. Higher is more patient."},
	{"flake_reruns", "Test re-runs", "Time, tests and disk", "",
		"Tests sometimes fail by chance. This is how many times failed tests run again before the worker is told to fix them. Higher hides more chance failures; 0 tells it at once."},
	{"dispatch_workflow", "Tests to start", "Time, tests and disk", "",
		"Some projects' tests do not start on their own. Name their GitHub workflow file here, such as tests.yml, and the factory starts it when a change shows no tests. Name only one that runs tests: one that deploys or releases would really do it."},
	{"ci_stalled_minutes", "Slow tests", "Time, tests and disk", "minutes",
		"When a change's tests have not finished after this many minutes, the coordinator is told to look. Raise it if your tests are slow."},
	{"main_red_minutes", "Broken main branch", "Time, tests and disk", "minutes",
		"While tests fail on the main branch, waiting changes do not merge. After this many minutes a worker is told to update its change or fix it. Lower acts sooner."},
	{"disk_full_percent", "Full disk", "Time, tests and disk", "percent",
		"When the disk is this percent full, no new agent starts and you are told. Lower leaves more room free."},
	{"start_minutes", "Time to start", "Engine: Agents", "minutes",
		"How many minutes an agent gets to start up. One that is not ready by then is closed. Raise it if your computer is slow."},
	{"idle_grace_seconds", "Pause before moving on", "Engine: Agents", "seconds",
		"How many seconds an agent must be still before the factory takes its turn as finished. Higher avoids mistaking a short pause for the end; lower moves on sooner."},
	{"quiet_minutes", "Silent agent", "Engine: Agents", "minutes",
		"An agent that shows no sign of life for this many minutes is interrupted, and a worker that waits without reporting gets a reminder. Lower finds stuck agents sooner but may disturb slow work."},
	{"interrupt_seconds", "Wait after interrupting", "Engine: Agents", "seconds",
		"A silent agent that was interrupted gets this many seconds to react; then it is closed. Higher gives it more time to recover."},
	{"blocked_minutes", "Stuck at a question", "Engine: Agents", "minutes",
		"How many minutes an agent may wait at a question from its own program, such as a permission, before it is closed. Higher gives you longer to answer it."},
	{"worker_restarts", "Worker restarts", "Engine: Agents", "",
		"How many times a worker that crashed or closed early is started again on one try. After that the coordinator decides. Higher keeps trying; lower asks sooner."},
	{"review_minutes", "Time for a review", "Engine: Reviews", "minutes",
		"How many minutes one review, or one check of a plan, may take before it is stopped. Raise it if your changes are large."},
	{"reviewer_retries", "Review retries", "Engine: Reviews", "",
		"How many times a review that ended without a result is run again. After that the coordinator decides. Higher keeps trying; lower asks sooner."},
	{"retro_after_rounds_with_majors", "Failing reviews in a row", "Engine: Reviews", "",
		"After this many reviews in a row with serious problems, a task gets a second look, or the coordinator decides. Lower steps in sooner."},
	{"retro_from_round", "Earliest second look", "Engine: Reviews", "",
		"Which review can first lead to that second look. At 3, the first two may fail without one. Higher lets a worker try longer alone."},
	{"second_reviewer", "Old second reviewer", "Engine: Reviews", "",
		"An older setting that picks the second reviewer model. It does nothing once you have changed Reviewer models; use those instead."},
	{"design_gate", "Design approval", "Engine: Reviews", "",
		"With \"owner\", a task planned as a design waits for your approval. The coordinator does not plan such tasks today, so this changes nothing yet."},
	{"coordinator_starts_per_hour", "Starts per hour", "Engine: The coordinator", "",
		"How many times an hour the coordinator may be started. It keeps one that crashes again and again from burning quota. Higher keeps trying longer."},
	{"coordinator_gap_minutes", "Pause between starts", "Engine: The coordinator", "minutes",
		"How many minutes must pass between two starts of the coordinator. Higher saves quota when it keeps crashing; lower brings it back sooner."},
	{"coordinator_silent_minutes", "Silent coordinator", "Engine: The coordinator", "minutes",
		"When the coordinator is told something and does nothing for this many minutes, it is restarted. Lower recovers sooner; higher waits longer before giving up on it."},
	{"heartbeat_minutes", "Regular check", "Engine: The coordinator", "minutes",
		"When nothing has come up for this many minutes, the coordinator is asked to look over all tasks. Lower finds forgotten tasks sooner but uses more quota."},
	{"handoff_minutes", "Time to write notes", "Engine: Quota", "minutes",
		"When quota runs low, a worker writes notes so the work can go on later. This is how many minutes it gets before it is closed. Higher leaves better notes but uses a little more quota."},
	{"pool_minutes", "Quota check", "Engine: Quota", "minutes",
		"How many minutes the factory trusts its last look at your quota. Lower notices sooner that an account runs low; higher looks less often."},
	{"checks_grace_minutes", "Wait for GitHub", "Engine: Retries and cleanup", "minutes",
		"How many minutes to give GitHub to start a change's tests before deciding that there are none. Raise it if your tests start slowly."},
	{"ensure_failures", "Failures before help", "Engine: Retries and cleanup", "",
		"When a step fails, such as opening a terminal or a request to GitHub, the factory tries it again. After this many failures in a row it stops and tells the coordinator. Higher tries longer."},
	{"ensure_backoff_minutes", "Wait before a retry", "Engine: Retries and cleanup", "minutes",
		"How many minutes to wait before trying a failed step again, or restarting a crashed worker. The wait doubles each time. Higher is gentler on a service that is down."},
	{"sweep_minutes", "Cleanup", "Engine: Retries and cleanup", "minutes",
		"How often, in minutes, the factory looks for terminals, folders and branches that were left behind, and tells the coordinator. Lower finds them sooner."},
}

// settingWordOf is the words of a setting and its place in the view; one
// without words keeps its key and goes last.
func settingWordOf(name string) (settingWord, int) {
	for i, w := range settingWords {
		if w.name == name {
			return w, i
		}
	}
	return settingWord{name: name, label: name}, len(settingWords)
}

func settingLabel(name string) string {
	w, _ := settingWordOf(name)
	return w.label
}

// SettingValue is a setting's value, or its range, with its unit.
func SettingValue(name, value string) string {
	w, _ := settingWordOf(name)
	if value == "1" {
		w.unit = strings.TrimSuffix(w.unit, "s")
	}
	return strings.TrimSpace(value + " " + w.unit)
}
