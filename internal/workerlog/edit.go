package workerlog

import (
	"github.com/kccarlos/herdr-sheepdog/internal/edit"
)

// WaitingEdits returns the calls that sess's worker waits with, its sub-agents'
// too: one of them may be the change to a file that its screen asks about
// (internal/edit says which). Only Claude Code's transcript is read, and only its
// recorded shape (testdata/claude/waiting-edits.jsonl). Reason(err) is
// ReasonUnreadable when a call may have been missed, which can be over in a
// moment; any other error means that there is no transcript to read. No pane's
// cursor moves.
func (r *Reader) WaitingEdits(sess Session) ([]edit.Call, error) {
	res, err := r.Resolve(sess)
	if err != nil {
		return nil, err
	}
	if res.Format != FormatClaude {
		return nil, missing(ReasonUnsupported, nil)
	}
	calls, err := waitingCalls(res.Path, true)
	if err != nil {
		return nil, err
	}
	err = r.eachSubagent(res.Path, func(more []call) { calls = append(calls, more...) })
	if err != nil {
		return nil, err
	}
	out := make([]edit.Call, 0, len(calls))
	for _, c := range calls {
		out = append(out, edit.Call{ID: c.id, Tool: c.name, Input: c.input, At: c.at})
	}
	return out, nil
}
