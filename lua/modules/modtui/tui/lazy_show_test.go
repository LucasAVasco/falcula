package tui

import (
	"fmt"
	"sync"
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

// Regression test for the TreeView.Draw index out of range [-1] panic when RemoveAllManagersFromSidebar races with Draw()
func TestSidebar_ConcurrentClearAndAddDuringDraw_DoesNotPanic(t *testing.T) {
	tt := newTestTui(t)

	var wg sync.WaitGroup
	wg.Add(2)

	// Goroutine 1: simulates script re-runs from the arguments tab clearing and repopulating the sidebar
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			man := manager.New(fmt.Sprintf("man-%d", i))
			svc1 := man.AddService(&testservice.Service{Name: "svc1"}, nil)
			svc2 := man.AddService(&testservice.Service{Name: "svc2"}, nil)
			_ = tt.AddManagerToSidebar(man)
			_ = tt.AddServiceToSidebar(man, svc1)
			_ = tt.AddServiceToSidebar(man, svc2)
			_ = tt.UpdateServiceStatusInSidebar(man, svc1)
			tt.RemoveAllManagersFromSidebar()
		}
	}()

	// Goroutine 2: triggers frequent draws concurrently (simulating focusMainPage / screen redraws)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			tt.app.Draw()
		}
	}()

	wg.Wait()
}
