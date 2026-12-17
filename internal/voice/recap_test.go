package voice

import (
	"strings"
	"testing"
)

// TestRecapRecentKeepsTheNewestWithinBudget: newest first within the
// budget, returned oldest first, the oldest included cut to its tail.
func TestRecapRecentKeepsTheNewestWithinBudget(t *testing.T) {
	r := Recap{Max: 3}
	r.Add(RecapUser, "dropped by Max")
	r.Add(RecapUser, "0123456789")
	r.Add(RecapAssistant, "abcde")
	r.Add(RecapSupervisor, "  ")
	r.Add(RecapSupervisor, "XYZ")
	if r.Len() != 3 {
		t.Fatalf("Len = %d, want 3", r.Len())
	}
	got := r.Recent(12)
	if len(got) != 3 || got[0].Text != "6789" || got[1].Text != "abcde" || got[2].Text != "XYZ" {
		t.Errorf("Recent = %+v", got)
	}
	if lines := RecapLines(got); lines != "User: 6789\nYou: abcde\nSupervisor update: XYZ" {
		t.Errorf("RecapLines = %q", lines)
	}
}

// TestRecapCutKeepsWhatWasHeard: a cut reply is replaced by its heard
// part; a reply heard not at all leaves the recap.
func TestRecapCutKeepsWhatWasHeard(t *testing.T) {
	r := Recap{}
	r.Add(RecapAssistant, "Auth is running the tests and then it deploys.")
	if !r.Cut("Auth is running the tests and then it deploys.", "Auth is running", 1500) {
		t.Fatal("no entry cut")
	}
	if lines := RecapLines(r.Recent(100)); !strings.HasPrefix(lines, "You (cut off after 2 s): Auth is running") {
		t.Errorf("lines = %q", lines)
	}
	r.Add(RecapAssistant, "Docs finished.")
	r.Cut("Docs finished.", "", 0)
	if got := r.Recent(100); len(got) != 1 {
		t.Errorf("an unheard reply stayed: %+v", got)
	}
}

// TestRecapLeavesOutAcksAndSelfRelays is dev/archive/history/bench-2026-10-03.md #9:
// the re-seed of a fresh session must not teach it the degraded
// session's habits — the bare "On it." / "checking" / "好的" it said
// while relaying a push's own question, its "<no speech detected>"
// placeholder, and the relayed question itself recorded as if the
// user had asked it.
func TestRecapLeavesOutAcksAndSelfRelays(t *testing.T) {
	r := Recap{}
	r.Add(RecapSupervisor, "测试跑完了，数量出来是三，应该是五。要我直接让 codex 把它修掉吗？")
	r.Add(RecapAssistant, "On it.")
	r.Add(RecapUser, "要我直接让 codex 把它修掉吗？") // the push's question heard back
	r.Add(RecapAssistant, "checking")
	r.Add(RecapAssistant, "好的。")
	r.Add(RecapAssistant, "<no speech detected>")
	r.Add(RecapUser, "让 codex 修掉吗") // short: the user's own answer, kept
	r.Add(RecapUser, "让 codex 修。")
	r.Add(RecapAssistant, "On it, telling codex to fix the count now.")
	got := RecapLines(r.Recent(1000))
	want := "Supervisor update: 测试跑完了，数量出来是三，应该是五。要我直接让 codex 把它修掉吗？\n" +
		"User: 让 codex 修掉吗\n" +
		"User: 让 codex 修。\n" +
		"You: On it, telling codex to fix the count now."
	if got != want {
		t.Errorf("recap =\n%s\nwant\n%s", got, want)
	}
	for _, ack := range []string{"On it.", "on it", "Checking", "好的", "收到。", "<no speech detected>"} {
		if !BareAck(ack) {
			t.Errorf("BareAck(%q) = false", ack)
		}
	}
	if BareAck("Docs finished.") {
		t.Error("BareAck took a real line")
	}
}

// The focus slot keeps the latest line, apart from the entries, and a
// reset forgets it.
func TestRecapFocusSlot(t *testing.T) {
	var r Recap
	r.SetFocus(" first ")
	r.SetFocus("second")
	r.Add(RecapUser, "how are the tests?")
	if r.Focus() != "second" || r.Len() != 1 {
		t.Fatalf("focus = %q, entries = %d", r.Focus(), r.Len())
	}
	if !IsFocus(map[string]any{TagFocus: true}) || IsFocus(nil) {
		t.Error("IsFocus")
	}
	r.Reset()
	if r.Focus() != "" || r.Len() != 0 {
		t.Errorf("after reset: focus = %q, entries = %d", r.Focus(), r.Len())
	}
}

func TestRecapCutZeroHeardDropsAndJoinsAround(t *testing.T) {
	t.Run("next_user_added_after_cut", func(t *testing.T) {
		var r Recap
		r.Add(RecapUser, "check auth")
		r.Add(RecapAssistant, "Auth is running the migration suite.")
		if !r.Cut("Auth is running the migration suite.", "", 0) {
			t.Fatal("expected Cut to match")
		}
		if len(r.Entries()) != 1 {
			t.Fatalf("entries after 0-heard cut = %+v, want 0-heard assistant removed", r.Entries())
		}
		r.Add(RecapUser, "and check docs")
		got := r.Entries()
		if len(got) != 1 || got[0].Role != RecapUser || got[0].Text != "check auth and check docs" {
			t.Fatalf("entries after join_around = %+v, want merged user utterance", got)
		}
	})

	t.Run("next_user_already_present_before_cut", func(t *testing.T) {
		var r Recap
		r.Add(RecapUser, "check auth")
		r.Add(RecapAssistant, "Auth is running the migration suite.")
		r.Add(RecapUser, "and check docs")
		if !r.Cut("Auth is running the migration suite.", "", 0) {
			t.Fatal("expected Cut to match")
		}
		got := r.Entries()
		if len(got) != 1 || got[0].Role != RecapUser || got[0].Text != "check auth and check docs" {
			t.Fatalf("entries after join_around = %+v, want merged user utterance", got)
		}
	})
}

func TestRecapCutEllipsisAndNote(t *testing.T) {
	var r Recap
	r.Add(RecapAssistant, "Auth is running the tests and then it deploys.")
	r.Cut("Auth is running the tests and then it deploys.", "Auth is running.", 1500)
	entries := r.Recent(200)
	lines := RecapLines(entries)
	want := "You (cut off after 2 s): Auth is running…"
	if lines != want {
		t.Fatalf("RecapLines = %q, want %q", lines, want)
	}
	if CutEllipsis("already…") != "already…" {
		t.Fatalf("CutEllipsis doubled ellipsis: %q", CutEllipsis("already…"))
	}
}

func TestRecapLateCutSkipsNewerReply(t *testing.T) {
	var r Recap
	r.Add(RecapUser, "check auth")
	r.Add(RecapAssistant, "The auth tests are running.")
	r.Add(RecapUser, "check docs")
	r.Add(RecapAssistant, "Docs are building.")
	if !r.Cut("The auth tests are running.", "The auth tests", 300) {
		t.Fatal("late cut did not find reply")
	}
	if got := r.Entries(); got[1].Text != "The auth tests" || got[3].Text != "Docs are building." {
		t.Fatalf("entries: %+v", got)
	}
}

func TestRecapUnheardAckJoinsUser(t *testing.T) {
	var r Recap
	r.Add(RecapUser, "check auth")
	r.Add(RecapAssistant, "On it.")
	r.Cut("On it.", "", 0)
	r.Add(RecapUser, "and docs")
	if got := r.Entries(); len(got) != 1 || got[0].Text != "check auth and docs" {
		t.Fatalf("entries: %+v", got)
	}
}

func TestRecapCutJoinsBargeInRecordedBeforeAssistant(t *testing.T) {
	var r Recap
	r.Add(RecapUser, "check auth")
	r.Add(RecapUser, "and docs")
	r.Add(RecapAssistant, "Auth tests are running.")
	r.Cut("Auth tests are running.", "", 0)
	if got := r.Entries(); len(got) != 1 || got[0].Text != "check auth and docs" {
		t.Fatalf("entries: %+v", got)
	}
}

func TestRecapLateCutDoesNotCutNewerSubstringReply(t *testing.T) {
	var r Recap
	r.AddSeq(RecapUser, "check auth")
	seq1 := r.AddSeq(RecapAssistant, "The auth tests are running.")
	r.AddSeq(RecapUser, "which tests?")
	r.AddSeq(RecapAssistant, "auth tests") // substring of turn 1's full text!

	if !r.CutSeq(seq1, "The auth tests are running.", "The auth", 300) {
		t.Fatal("CutSeq did not find turn 1")
	}
	got := r.Entries()
	if len(got) != 4 || got[1].Text != "The auth" || !got[1].Cut || got[3].Text != "auth tests" || got[3].Cut {
		t.Fatalf("entries = %+v, want turn 1 cut to %q and turn 2 intact %q", got, "The auth", "auth tests")
	}
}

func TestRecapLateUnheardAckAfterBargeInSettledJoinsUser(t *testing.T) {
	var r Recap
	r.AddSeq(RecapUser, "check auth")
	ackSeq := r.AddSeq(RecapAssistant, "On it.")
	// Barge-in user turn and its new reply settle before Turn 1's flushed(0ms) arrives.
	r.AddSeq(RecapUser, "and check docs")
	r.AddSeq(RecapAssistant, "Checking both auth and docs.")

	r.CutSeq(ackSeq, "On it.", "", 0)
	got := r.Entries()
	if len(got) != 2 || got[0].Role != RecapUser || got[0].Text != "check auth and check docs" || got[1].Text != "Checking both auth and docs." {
		t.Fatalf("entries = %+v, want joined user turn followed by intact new reply", got)
	}
}
