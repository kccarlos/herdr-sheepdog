package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/web"
)

func printDevicesUsage(w io.Writer) {
	fprintln(w, "usage: sheepdog devices [flags]")
	fprintln(w, "       sheepdog devices --remove DEVICE")
	fprintln(w, "")
	fprintln(w, "Lists the phones, tablets and browsers paired with this computer. --remove takes one off:")
	fprintln(w, "it disconnects at once and must scan a new code to come back.")
	fprintln(w, "")
	fprintln(w, "flags:")
	fprintln(w, "  --remove DEVICE   its name, or its id from the list; asks first, at a terminal only")
	fprintln(w, "  --config PATH     config file (default ~/.config/sheepdog/config.toml)")
	fprintln(w, "  --env-file PATH   env file (default ./.env, else ~/.config/sheepdog/.env, as serve)")
}

// runDevices implements `sheepdog devices` over the routes the setup page uses.
func runDevices(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	in := newPrompter(stdin, stderr)
	in.ctx = ctx
	return runDevicesWith(ctx, args, in, stdout, stderr)
}

func runDevicesWith(ctx context.Context, args []string, in *prompter, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("devices", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printDevicesUsage(stderr) }
	configPath := fs.String("config", "", "config file")
	envFile := fs.String("env-file", "", "env file")
	remove := fs.String("remove", "", "remove this device")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if fs.NArg() > 0 {
		fprintf(stderr, "sheepdog devices: unexpected %q\n", fs.Arg(0))
		return 2
	}
	if *remove != "" && in.tty == nil {
		fprintln(stderr, "sheepdog devices: --remove asks first, so run it in your own terminal. Nothing was removed.")
		return 1
	}
	base, port, code := ownDaemon("devices", *configPath, *envFile, stderr)
	if code != 0 {
		return code
	}
	var list struct{ Devices []web.Device }
	if err := getJSON(ctx, base, "/api/devices", &list); err != nil {
		fprintf(stderr, "sheepdog devices: %s\n", daemonFailure(ctx, err, port))
		return 1
	}
	if *remove != "" {
		return removeDevice(ctx, base, port, *remove, list.Devices, in, stdout, stderr)
	}
	if len(list.Devices) == 0 {
		fprintln(stdout, "No device is paired. To pair one: sheepdog pair")
		return 0
	}
	for _, d := range list.Devices {
		seen := "never"
		if !d.LastSeen.IsZero() {
			seen = ago(time.Now(), d.LastSeen)
		}
		fprintf(stdout, "%s\n  %s, paired %s, last seen %s\n  id %s\n", deviceName(d), printable(d.Kind), d.Created.Local().Format("2 Jan 2006"), seen, printable(d.ID))
	}
	fprintln(stdout, "")
	fprintln(stdout, "To remove one: sheepdog devices --remove ID")
	return 0
}

// deviceName is the name for a terminal: the device chose it.
func deviceName(d web.Device) string { return cmp.Or(printable(d.Name), "(no name)") }

// removeDevice asks, then removes the one device that has this id, or else this name.
func removeDevice(ctx context.Context, base string, port int, which string, devices []web.Device, in *prompter, stdout, stderr io.Writer) int {
	var found []web.Device
	for _, d := range devices {
		if d.ID == which {
			found = []web.Device{d}
			break
		}
		if strings.EqualFold(deviceName(d), which) {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		why := "no paired device has this name or id"
		if len(found) > 1 {
			why = fmt.Sprintf("%d devices have this name: use the id", len(found))
		}
		fprintf(stderr, "sheepdog devices: %s. sheepdog devices lists them. Nothing was removed.\n", why)
		return 1
	}
	d := found[0]
	yes, err := in.yesNo(fmt.Sprintf("Remove %s (%s, id %s)? It disconnects now and must scan a new code to come back.", deviceName(d), printable(d.Kind), printable(d.ID)), false)
	if err != nil || !yes {
		fprintln(stderr, "Nothing was removed.")
		return 1
	}
	if err := sendOnce(ctx, http.MethodDelete, base, "/api/devices/"+url.PathEscape(d.ID), nil, nil, 15*time.Second); err != nil {
		why := strings.TrimSuffix(daemonFailure(ctx, err, port), ".")
		fprintf(stderr, "sheepdog devices: %s. sheepdog devices shows whether it is still paired.\n", why)
		return 1
	}
	fprintf(stdout, "%s is removed. An AI personal assistant that it connected stays: sheepdog connect lists them.\n", deviceName(d))
	return 0
}
