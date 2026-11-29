package process

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LucasAVasco/falcula/internal/testutil"
	"github.com/LucasAVasco/falcula/multiplexer"
	"github.com/LucasAVasco/falcula/provider/base"
	"github.com/LucasAVasco/falcula/service/iface"
)

func newProvider(prepare, main *Command) *Provider {
	mux := multiplexer.New(func(_ *multiplexer.Client, b []byte) (int, error) { return len(b), nil })
	cfg := ProviderConfig{}
	cfg.Multiplexer = mux
	cfg.Name = "prov"
	return New(&cfg, prepare, main)
}

func TestService_NilCommand_EndsImmediately(t *testing.T) {
	svc := newProvider(nil, nil).NewService(nil)

	called := false
	step, err := svc.Prepare(func(info *iface.ExitInfo, err error) {
		called = info != nil && !info.HasError() && err == nil
	})
	if err != nil || step != nil || !called {
		t.Fatalf("Prepare = %v, %v; callback called = %v", step, err, called)
	}
}

func TestService_RunsTheCommandAndReportsItsExit(t *testing.T) {
	testutil.RequireShell(t)
	svc := newProvider(nil, &Command{Shell: true, Command: []string{"exit 7"}}).NewService(nil)

	exited := make(chan *iface.ExitInfo, 1)
	step, err := svc.Start(func(info *iface.ExitInfo, err error) { exited <- info })
	if err != nil {
		t.Fatal(err)
	}

	select {
	case info := <-exited:
		if info.Code != 7 {
			t.Fatalf("callback exit information = %+v", info)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the callback was not called")
	}
	if info, _ := step.Wait(); info.Code != 7 {
		t.Fatalf("Wait = %+v", info)
	}
}

func TestService_NamesAndOptions(t *testing.T) {
	disabled := true
	p := newProvider(nil, nil)

	svc := p.NewService(&ServiceOpts{ServiceOpts: base.ServiceOpts{StartDisabled: &disabled}})
	if svc.GetName() != "prov" || p.GetName() != "prov" || !svc.GetOpts().StartDisabled {
		t.Fatalf("name = %q, opts = %+v", svc.GetName(), svc.GetOpts())
	}
	if named := p.Provider.NewService("api", nil); named.GetName() != "prov.api" {
		t.Fatalf("named service = %q", named.GetName())
	}
}

func TestService_CommandThatCannotStart_ReportsTheErrorWhenWaiting(t *testing.T) {
	svc := newProvider(nil, &Command{Command: []string{"/nonexistent/command"}}).NewService(nil)

	exited := make(chan *iface.ExitInfo, 1)
	step, err := svc.Start(func(info *iface.ExitInfo, _ error) { exited <- info })
	if err != nil {
		t.Fatalf("the process starts inside the step, Start must not fail: %v", err)
	}

	if _, err := step.Wait(); err == nil || !strings.Contains(err.Error(), "error starting process") {
		t.Fatalf("Wait must return the start error, got %v", err)
	}
	select {
	case info := <-exited:
		if info.Error == nil {
			t.Fatal("the callback must receive the start error")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the callback was not called")
	}
}

func runStep(t *testing.T, start func(iface.OnExitCallback) (iface.Step, error)) {
	t.Helper()
	step, err := start(func(*iface.ExitInfo, error) {})
	if err != nil {
		t.Fatal(err)
	}
	if step != nil {
		if info, err := step.Wait(); err != nil || info.HasError() {
			t.Fatalf("step failed: info=%+v err=%v", info, err)
		}
	}
}

func TestService_CwdPrecedence(t *testing.T) {
	testutil.RequireShell(t)
	provDir := t.TempDir()
	svcDir := t.TempDir()
	cmdDir := t.TempDir()

	mux := multiplexer.New(func(_ *multiplexer.Client, b []byte) (int, error) { return len(b), nil })
	cfg := ProviderConfig{
		Opts: ProviderOpts{Cwd: provDir},
	}
	cfg.Multiplexer = mux
	cfg.Name = "prov"

	p := New(
		&cfg,
		&Command{Shell: true, Command: []string{"touch from_prepare"}},
		&Command{Dir: cmdDir, Shell: true, Command: []string{"touch from_main"}},
	)

	// Inherits provider cwd for prepare, uses command.Dir for main
	svc1 := p.NewService(nil)
	runStep(t, svc1.Prepare)
	runStep(t, svc1.Start)
	if _, err := os.Stat(filepath.Join(provDir, "from_prepare")); err != nil {
		t.Errorf("prepare did not run in provider cwd: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cmdDir, "from_main")); err != nil {
		t.Errorf("main did not run in command.Dir: %v", err)
	}

	// ServiceOpts.Cwd overrides provider cwd (while command.Dir still takes precedence)
	svc2 := p.NewService(&ServiceOpts{Cwd: &svcDir})
	runStep(t, svc2.Prepare)
	if _, err := os.Stat(filepath.Join(svcDir, "from_prepare")); err != nil {
		t.Errorf("prepare did not run in service cwd override: %v", err)
	}
}

func TestDirectNewService_RunsWithoutProvider(t *testing.T) {
	testutil.RequireShell(t)
	dir := t.TempDir()
	disabled := true
	file := "/abs/main.go"

	mux := multiplexer.New(func(_ *multiplexer.Client, b []byte) (int, error) { return len(b), nil })
	svc := NewService(
		&base.ServiceConfig{Multiplexer: mux, Name: "direct"},
		&Command{Shell: true, Command: []string{"touch prepared"}},
		&Command{Shell: true, Command: []string{"touch started"}},
		&ServiceOpts{
			ServiceOpts: base.ServiceOpts{StartDisabled: &disabled, File: &file},
			Cwd:         &dir,
		},
	)

	if svc.GetName() != "direct" || !svc.GetOpts().StartDisabled || svc.GetFile() != file || svc.Config.Color == nil {
		t.Fatalf("unexpected direct service config: name=%q opts=%+v file=%q color=%v",
			svc.GetName(), svc.GetOpts(), svc.GetFile(), svc.Config.Color)
	}

	runStep(t, svc.Prepare)
	runStep(t, svc.Start)
	for _, f := range []string{"prepared", "started"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("direct service did not create %s in cwd: %v", f, err)
		}
	}
}
