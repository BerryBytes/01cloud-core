//go:build e2e

package e2e

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"
)

// suite is the shared environment created once in TestMain.
var suite *TestEnv

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	flag.Parse()
	start := time.Now()

	// `go test -timeout` panics the test binary without running defers. Tear down on our
	// own a little before that deadline so a hung run still cleans up.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if f := flag.Lookup("test.timeout"); f != nil {
		if d, err := time.ParseDuration(f.Value.String()); err == nil && d > 2*time.Minute {
			t := time.AfterFunc(d-90*time.Second, func() {
				logf("approaching -timeout %s: tearing down before go test panics", d)
				dumpOnFailure()
				current.Load().Down()
				os.Exit(2)
			})
			defer t.Stop()
		}
	}

	// Ctrl-C / SIGTERM (e.g. CI cancellation) still tears everything down.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigs)
	go func() {
		sig, ok := <-sigs
		if !ok {
			return
		}
		logf("received %s: tearing down", sig)
		cancel()
		current.Load().Down()
		os.Exit(130)
	}()

	env, err := Up(ctx)
	suite = env
	defer func() {
		current.Load().Down()
		logf("total wall time %s", time.Since(start).Round(time.Second))
	}()
	if err != nil {
		logf("SETUP FAILED: %v", err)
		dumpOnFailure()
		return 1
	}
	logf("infrastructure ready in %s", time.Since(start).Round(time.Second))

	code := m.Run()
	if code != 0 {
		dumpOnFailure()
	}
	return code
}

// dumpOnFailure prints the worker log tail so failures are diagnosable from CI output alone.
func dumpOnFailure() {
	e := current.Load()
	if e == nil || e.Wkr == nil {
		return
	}
	logf("--- worker log (last 200 lines; full log: %s) ---\n%s\n--- end worker log ---",
		e.Wkr.LogPath, e.Wkr.Tail(200))
}
