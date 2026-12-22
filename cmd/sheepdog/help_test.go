package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

// Every command's --help only prints help: it must not connect to the daemon
// the config names (`setup --help` and five others did, for the notices).
func TestHelpNeverDialsTheDaemon(t *testing.T) {
	var conns atomic.Int32
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "sheepdog")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), fmt.Appendf(nil, "[web]\nport = %s\n", u.Port()), 0o600); err != nil {
		t.Fatal(err)
	}

	var usage strings.Builder
	printUsage(&usage)
	var names []string
	for _, m := range regexp.MustCompile(`(?m)^  ([a-z][a-z-]*) `).FindAllStringSubmatch(usage.String(), -1) {
		names = append(names, m[1])
	}
	names = append(names, devOrder...)

	for _, name := range names {
		for _, help := range []string{"--help", "-h"} {
			cli(context.Background(), []string{name, help}, io.Discard, io.Discard)
			// A connection is counted when the server accepts it, which the
			// client's request (answered before cli returns) waits for.
			if n := conns.Swap(0); n != 0 {
				t.Errorf("sheepdog %s %s connected to the daemon %d times", name, help, n)
			}
		}
	}

	// The control: without --help, the notices do reach this server.
	cliNotices(context.Background(), []string{"setup"}, io.Discard)
	if conns.Load() == 0 {
		t.Error("cliNotices(setup) did not reach the daemon: this test can see nothing")
	}
}
