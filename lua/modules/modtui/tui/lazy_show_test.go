package tui

import (
	"testing"

	"github.com/LucasAVasco/falcula/internal/testutil/testruntime"
	"github.com/LucasAVasco/falcula/internal/testutil/testservice"
	"github.com/LucasAVasco/falcula/service/manager"

	"github.com/gdamore/tcell/v2"
)

func TestShow_PopulatesPreExistingManagersAndServices(t *testing.T) {
	runtime := testruntime.New(t, nil, nil)

	// Create a manager and services BEFORE the TUI is ever shown (e.g. opened later via Alt+T)
	man := manager.New("backend")
	man.AddService(&testservice.Service{Name: "api"}, nil)
	man.AddService(&testservice.Service{Name: "worker"}, nil)
	runtime.AddManager(man)

	screen := tcell.NewSimulationScreen("UTF-8")
	tt := &testTui{screen: screen, calls: make(chan string, 10)}
	tt.Tui = New(&Config{
		Runtime: runtime,
		Screen:  screen,
	})
	if err := tt.Show(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		tt.Hide()
		tt.WaitForHide()
	})

	for _, label := range []string{"backend", "api", "worker"} {
		if !tt.waitForCell(t, label, func(tcell.Style) bool { return true }) {
			t.Errorf("sidebar must display pre-existing item %q when TUI is opened lazily", label)
		}
	}
}
