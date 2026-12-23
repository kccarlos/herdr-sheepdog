package main

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

type openRouterNoCredit struct{}

func (openRouterNoCredit) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"data":[{"id":"a/b"}]}`
	if strings.HasSuffix(r.URL.Path, "/key") {
		body = `{"data":{"is_free_tier":true}}`
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// A key that works but has no credit behind it is saved, and keys set says
// what to do about it.
func TestKeysSetPrintsTheFixOfAWarning(t *testing.T) {
	noOnboardKeys(t)
	old := onboardEndpoints
	onboardEndpoints = func() onboard.Endpoints {
		ep := onboard.DefaultEndpoints()
		ep.HTTP = &http.Client{Transport: openRouterNoCredit{}}
		return ep
	}
	t.Cleanup(func() { onboardEndpoints = old })
	cfgPath, _, _ := lifeSetup(t, "")
	var out, errb strings.Builder
	code := runKeys(context.Background(), []string{"set", "openrouter", "--stdin", "--config", cfgPath}, strings.NewReader("sk-or-test\n"), &out, &errb)
	env, _ := onboard.ReadEnvFile(filepath.Join(filepath.Dir(cfgPath), ".env"))
	if code != 0 || env["OPENROUTER_API_KEY"] == "" || !strings.Contains(out.String(), "fix: buy credits at https://openrouter.ai/settings/credits") {
		t.Errorf("exit %d\n%s%s", code, out.String(), errb.String())
	}
}
