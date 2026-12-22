package brain

import (
	"strings"
	"time"
)

// FreeTrialNotice is the line the model pickers show while the orchestrator
// runs on a free Gemini key.
const FreeTrialNotice = "You are on the free trial. For daily use, add a DeepSeek or Anthropic key with sheepdog setup on your computer, or turn on billing for your Gemini key."

// freeTierSeenFor is how long one refusal proves the free tier: a key in
// daily use runs into the limit again the next day, and a key whose billing
// was turned on stops saying so.
const freeTierSeenFor = 24 * time.Hour

// noteFreeTier remembers that Google refused a call on its free tier's daily
// limit. markDown calls it, which a per-minute limit never reaches. The
// refusal is the only sign there is: an AI Studio key looks the same with
// billing on.
func (b *Brain) noteFreeTier(provider string, err error) {
	if provider != ProviderGemini || !hasAny(strings.ToLower(err.Error()), "freetier", "free_tier", "free tier") {
		return
	}
	b.mu.Lock()
	b.freeTierSeen = b.cfg.Now()
	b.mu.Unlock()
}

// FreeTrial is FreeTrialNotice while the selected provider is Gemini and its
// key was seen on the free tier in the last day, else "".
func (b *Brain) FreeTrial() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.curProvider != ProviderGemini || b.freeTierSeen.IsZero() || b.cfg.Now().Sub(b.freeTierSeen) >= freeTierSeenFor {
		return ""
	}
	return FreeTrialNotice
}
