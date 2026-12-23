package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// `sheepdog init`'s key questions (init_flow.go).

// key asks for k once per run (a key two choices share is asked once).
func (f *initFlow) key(k initKey) (string, error) {
	if v, ok := f.have[k.env]; ok {
		return v, nil
	}
	v, err := initAskKey(f.ctx, k, f.existing, f.in, f.o.skipValidate, f.out)
	if err != nil {
		return "", err
	}
	f.have[k.env] = v
	if v != "" && (v != k.saved || f.existing[k.env] != "") {
		f.keys[k.env] = v
	}
	return v, nil
}

// initAskKey gets one key: the existing one (kept on request or in
// non-interactive mode), the environment's (non-interactive), or typed
// in without echo; validated live unless skip.
func initAskKey(ctx context.Context, k initKey, existing map[string]string, in *prompter, skip bool, out io.Writer) (string, error) {
	have := onboard.OrDefault(existing[k.env], k.saved)
	if in.nonInteractive {
		v := strings.TrimSpace(os.Getenv(k.env))
		if v == "" {
			v = have
		}
		if v == "" {
			if k.optional {
				return "", nil
			}
			if cmd := onboard.KeysSetCommand(k.env); cmd != "" {
				return "", fmt.Errorf("%s: not set in the environment or the env file — fix: the person runs %s in their own terminal, then this again", k.env, cmd)
			}
			return "", fmt.Errorf("%s: not set in the environment or the env file — fix: run sheepdog setup in your own terminal, where it asks for the key", k.env)
		}
		if skip {
			// Saved without a live check: say so, so a wrong key is not
			// found only when the phone cannot talk.
			fprintf(out, "  %s will be saved without checking it (--skip-validate): run sheepdog doctor to check it\n", k.env)
		} else if r := k.check(ctx, v); r.Status == onboard.Fail {
			return "", fmt.Errorf("%s: %s — fix: %s", k.env, r.Detail, r.Fix)
		}
		return v, nil
	}
	if have != "" {
		keep, err := in.yesNo(fmt.Sprintf("%s is already saved. Keep it?", k.env), true)
		if err != nil {
			return "", err
		}
		if keep {
			return have, nil
		}
	}
	unchecked := "" // the key the network kept from being checked
	for attempt := 0; attempt < 3; attempt++ {
		label := k.label
		if unchecked != "" {
			label += " (Enter to check the same key again)"
		} else if k.optional {
			label += " (optional for a local server; Enter to skip)"
		}
		v, err := in.secret(label)
		if err != nil {
			return "", err
		}
		if v = onboard.OrDefault(v, unchecked); v == "" {
			if k.optional {
				return "", nil
			}
			fprintln(out, "  a key is needed")
			continue
		}
		if skip {
			return v, nil
		}
		r := k.check(ctx, v)
		if r.Status != onboard.Fail {
			fprintln(out, "  "+r.Line())
			return v, nil
		}
		if r.Problem != onboard.KeyUnreachable {
			unchecked = ""
			fprintln(out, "  "+r.Line())
			continue
		}
		unchecked = v
		what, _, _ := strings.Cut(r.Detail, ":")
		fprintln(out, "  "+what+". That is the network, not your key.")
		yes, err := in.yesNo("Save the key without checking it, and go on?", true)
		if err != nil {
			return "", err
		}
		if yes {
			fprintln(out, "  Not checked. When the network works, run: sheepdog doctor")
			return v, nil
		}
	}
	if unchecked != "" {
		return "", fmt.Errorf("%s: the network did not answer, so the key was not checked and nothing was saved. When the network works, run sheepdog setup again", k.env)
	}
	return "", fmt.Errorf("%s: no working key after 3 tries, so nothing was saved. Get a key at the address above, then run sheepdog setup again", k.env)
}

// resultOf is a check as a doctor-style result.
func resultOf(c onboard.Check) onboard.Result {
	r := onboard.Result{Name: c.Name, Detail: c.Detail, Fix: c.Fix, Problem: c.Problem}
	switch c.Status {
	case "ok":
		r.Status = onboard.OK
	case "warn":
		r.Status = onboard.Warn
	case "fail":
		r.Status = onboard.Fail
	default:
		r.Status = onboard.Skip
	}
	return r
}
