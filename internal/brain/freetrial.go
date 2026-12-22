package brain

import (
	"strings"
	"time"
)

// FreeTrialNotice is the line the model pickers show after Google refused a
// call on its free tier's daily limit. It says what happened, not what the key
// is now, so it stays true when billing was turned on since.
const FreeTrialNotice = "Google's free limit was reached. Add a DeepSeek or Anthropic key with sheepdog setup on your computer, or turn on billing for your Gemini key."

// freeTierSeenFor is how long the notice stays without a successful call: the
// daily limit has reset by then.
const freeTierSeenFor = 24 * time.Hour

// noteFreeTier remembers that Google refused a call on its free tier's daily
// limit; answered forgets it. markDown calls it, which a per-minute limit
// never reaches. The refusal is the only sign there is: an AI Studio key looks
// the same with billing on.
func (b *Brain) noteFreeTier(provider string, err error) {
	if provider != ProviderGemini || !hasAny(strings.ToLower(err.Error()), "freetier", "free_tier", "free tier") {
		return
	}
	b.mu.Lock()
	b.freeTierSeen = b.cfg.Now()
	b.mu.Unlock()
}

// FreeTrial is FreeTrialNotice while the selected provider is Gemini, its free
// limit was reached in the last day and it has not answered since, else "".
func (b *Brain) FreeTrial() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.curProvider != ProviderGemini || b.freeTierSeen.IsZero() || b.cfg.Now().Sub(b.freeTierSeen) >= freeTierSeenFor {
		return ""
	}
	return FreeTrialNotice
}
