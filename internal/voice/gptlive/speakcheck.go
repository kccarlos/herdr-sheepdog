package gptlive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// CheckSentence is what a speak check asks the model to say.
const CheckSentence = "This is a connection check. Say only: Voice check."

// SpeakCheck opens one Live session on model with the voice's own
// instructions and voice, asks it to say one short sentence and waits
// for the first audio of the answer, then closes the session. It proves
// that model can run this voice before it is saved; the session itself
// connects only at the next speech, so without this a bad model shows up
// only then. ctx bounds the whole check. The open session is billed by
// the minute, so it is closed as soon as audio arrives.
func SpeakCheck(ctx context.Context, cfg Config, model string) error {
	if cfg.APIKey == "" {
		return ErrNoAPIKey
	}
	cfg.Model = model
	return speakCheck(ctx, wsDialer{}, cfg.withDefaults())
}

func speakCheck(ctx context.Context, d Dialer, cfg Config) error {
	conn, err := d.Dial(ctx, cfg.URL, cfg.APIKey)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	instructions := ""
	if cfg.Instructions != nil {
		if instructions, err = cfg.Instructions(); err != nil {
			return err
		}
	}
	if err := conn.Send(ctx, startEvent{Type: evSessionStart, EventID: "check_start", Session: sessionConfig{
		Model: cfg.Model, Instructions: instructions,
		Audio:      audioConfig{Format: audioFormat{Type: "audio/pcm", Rate: SampleRate}, Output: audioOutput{Voice: cfg.Voice}},
		Delegation: delegationCfg{Type: "client"},
	}}); err != nil {
		return err
	}
	started := false
	for {
		raw, err := conn.Receive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				if !started {
					return fmt.Errorf("gptlive: %s did not start: %w", cfg.Model, ctx.Err())
				}
				return fmt.Errorf("gptlive: %s did not speak: %w", cfg.Model, ctx.Err())
			}
			return err
		}
		var ev serverEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			continue
		}
		switch ev.Type {
		case evSessionStarted:
			started = true
			if err := conn.Send(ctx, appendEvent{Type: evInstructionsAppend, EventID: "check_say", Content: CheckSentence}); err != nil {
				return err
			}
		case evOutputAudioDelta:
			if ev.Delta == "" {
				continue
			}
			// Best effort: a clean close ends the billed session now.
			_ = conn.Send(ctx, closeEvent{Type: evSessionClose, EventID: "check_close"})
			return nil
		case evError:
			if e := ev.Error; e != nil {
				return fmt.Errorf("gptlive: %s: %s", e.Code, e.Message)
			}
			return errors.New("gptlive: error event")
		case evSessionClosed:
			return fmt.Errorf("gptlive: %s closed the session before speaking (%s)", cfg.Model, ev.Reason)
		}
	}
}
