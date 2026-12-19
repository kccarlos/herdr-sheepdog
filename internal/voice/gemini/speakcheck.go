package gemini

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/genai"
)

// CheckSentence is what a speak check asks the model to say.
const CheckSentence = "This is a connection check. Say only: Voice check."

// SpeakCheck opens one Live session on model with the voice's own
// connect config (cfg's backend, prompt, voice and tools; no resumption
// handle), asks it to say one short sentence and waits for the first
// audio of the answer, then closes. It proves that model can run this
// voice before it is saved, which setupComplete alone does not (a model
// can accept the setup and still never speak). ctx bounds the whole
// check; the first key in cfg.APIKeys is used.
func SpeakCheck(ctx context.Context, cfg Config, model string) error {
	if len(cfg.APIKeys) == 0 {
		return ErrNoAPIKeys
	}
	if v := cfg.Vertex; v != nil && (v.Project == "" || v.Location == "") {
		return ErrVertexConfig
	}
	cfg.Model = model
	return speakCheck(ctx, newSDKDialer(cfg.Vertex), cfg.withDefaults())
}

func speakCheck(ctx context.Context, d Dialer, cfg Config) error {
	prompt, err := systemPrompt(cfg)
	if err != nil {
		return err
	}
	conn, err := d.Dial(ctx, cfg.APIKeys[0], cfg.Model, liveConfig(cfg, prompt, ""))
	if err != nil {
		return err
	}
	// Closing the connection also ends the reader below.
	defer func() { _ = conn.Close() }()
	type result struct {
		msg *genai.LiveServerMessage
		err error
	}
	ch := make(chan result)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			m, err := conn.Receive()
			select {
			case ch <- result{m, err}:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	setup := false
	for {
		select {
		case <-ctx.Done():
			if !setup {
				return fmt.Errorf("gemini: %s did not confirm its setup: %w", cfg.Model, ctx.Err())
			}
			return fmt.Errorf("gemini: %s did not speak: %w", cfg.Model, ctx.Err())
		case r := <-ch:
			if r.err != nil {
				return r.err
			}
			m := r.msg
			if m == nil {
				continue
			}
			if !setup {
				if m.SetupComplete == nil {
					return errors.New("gemini: the Live session did not confirm its setup")
				}
				setup = true
				if err := conn.SendClientContent(genai.LiveClientContentInput{
					Turns:        []*genai.Content{{Role: "user", Parts: []*genai.Part{{Text: CheckSentence}}}},
					TurnComplete: genai.Ptr(true),
				}); err != nil {
					return err
				}
				continue
			}
			if m.ToolCall != nil {
				// The model answered, with a tool call instead of speech:
				// it can run this voice.
				return nil
			}
			sc := m.ServerContent
			if sc == nil {
				continue
			}
			if sc.ModelTurn != nil {
				for _, p := range sc.ModelTurn.Parts {
					if p != nil && p.InlineData != nil && len(p.InlineData.Data) > 0 {
						return nil
					}
				}
			}
			if sc.TurnComplete {
				return fmt.Errorf("gemini: %s finished its answer without audio", cfg.Model)
			}
		}
	}
}
