package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/identity"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
)

// runPushSettled implements `sheepdog dev push-settled`: one silent push to
// every registered phone, to see on a real iPhone whether and when iOS wakes the
// app for one (dev/reference/push.md "A question that was answered").
func runPushSettled(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("push-settled", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "", "config file")
	number := fs.Int("number", 7, "the number the app's icon should change to")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fprintf(stderr, "sheepdog push-settled: %v\n", err)
		return 1
	}
	id, err := identity.DaemonID(cfg.DataDir)
	if err != nil {
		fprintf(stderr, "sheepdog push-settled: %v\n", err)
		return 1
	}
	tried, err := push.TrySettled(ctx, push.Config{
		Mode: cfg.Push.EffectiveMode(), RelayURL: cfg.Push.Relay.URL,
		KeyPath: cfg.Push.APNs.KeyPath, KeyID: cfg.Push.APNs.KeyID, TeamID: cfg.Push.APNs.TeamID, Topic: cfg.Push.APNs.Topic,
		DataDir: cfg.DataDir, ComputerID: id,
	}, *number)
	if err != nil {
		fprintf(stderr, "sheepdog push-settled: %v\n", err)
		return 1
	}
	if len(tried) == 0 {
		fprintln(stderr, "sheepdog push-settled: no phone is registered")
		return 1
	}
	code := 0
	for _, t := range tried {
		result := "sent"
		if t.Problem != "" {
			result, code = t.Problem, 1
		}
		fprintf(stdout, "%s  phone …%s  %s\n", time.Now().Format("15:04:05.000"), t.Phone, result)
	}
	return code
}
