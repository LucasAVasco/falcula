package tui

import (
	"testing"
	"time"

	"github.com/LucasAVasco/falcula/internal/testutil/testservice"
	"github.com/LucasAVasco/falcula/service/enhanced"
	"github.com/LucasAVasco/falcula/service/manager"
	"github.com/LucasAVasco/falcula/service/status"

	"github.com/gdamore/tcell/v2"
)

func addNamedServices(t *testing.T, tt *testTui, names ...string) []*enhanced.EnhancedService {
	t.Helper()

	man := manager.New("man")
	if err := tt.AddManagerToSidebar(man); err != nil {
		t.Fatal(err)
	}
	services := make([]*enhanced.EnhancedService, 0, len(names))
	for _, name := range names {
		svc := man.AddService(&testservice.Service{Name: name}, nil)
		if err := tt.AddServiceToSidebar(man, svc); err != nil {
			t.Fatal(err)
		}
		services = append(services, svc)
	}

	// Root -> manager -> first service
	tt.screen.InjectKey(tcell.KeyDown, 0, tcell.ModNone)
	tt.screen.InjectKey(tcell.KeyDown, 0, tcell.ModNone)
	if !tt.waitForCell(t, names[0], func(style tcell.Style) bool { return style == tt.config.Theme.SelectionStyle() }) {
		t.Fatal("the first service was not selected")
	}

	return services
}

func TestVisualMode_SelectConfirmAppendAndExecuteAction(t *testing.T) {
	tt := newTestTui(t)
	services := addNamedServices(t, tt, "svca", "svcb", "svcc", "svcd")
	svca, svcb, svcc, svcd := services[0], services[1], services[2], services[3]

	th := tt.config.Theme
	visualStyle := func(style tcell.Style) bool {
		fg, bg, _ := style.Decompose()
		return fg == th.VisualSelectionForeground && bg == th.VisualSelectionBackground
	}

	// Start visual mode on svca and extend to svcb
	tt.screen.InjectKey(tcell.KeyRune, 'v', tcell.ModNone)
	if !tt.waitForCell(t, "VISUAL (1)", foreground(th.BorderFocused)) {
		t.Fatal("sidebar title must show visual mode with 1 selected node")
	}

	tt.screen.InjectKey(tcell.KeyDown, 0, tcell.ModNone) // cursor on svcb
	if !tt.waitForCell(t, "VISUAL (2)", foreground(th.BorderFocused)) {
		t.Fatal("sidebar title must show visual mode with 2 selected nodes")
	}
	if !tt.waitForCell(t, "svca", visualStyle) {
		t.Fatal("svca must be highlighted with VisualSelectionStyle")
	}

	// Confirm with Enter -> exits visual mode, keeps 2 selected
	tt.screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Selected (2)", foreground(th.BorderFocused)) {
		t.Fatal("sidebar title must show 2 confirmed selected nodes after Enter")
	}

	// Move to svcd (skipping svcc) and toggle with Space
	tt.screen.InjectKey(tcell.KeyDown, 0, tcell.ModNone) // svcc
	tt.screen.InjectKey(tcell.KeyDown, 0, tcell.ModNone) // svcd
	tt.screen.InjectKey(tcell.KeyRune, ' ', tcell.ModNone)
	if !tt.waitForCell(t, "Selected (3)", foreground(th.BorderFocused)) {
		t.Fatal("sidebar title must show 3 selected nodes after Space on svcd")
	}

	// Start visual mode on svcd, move up to svcc, then press Esc -> aborts only the new range, keeping the 3 confirmed
	tt.screen.InjectKey(tcell.KeyRune, 'v', tcell.ModNone)
	tt.screen.InjectKey(tcell.KeyUp, 0, tcell.ModNone) // svcc
	if !tt.waitForCell(t, "VISUAL (4)", foreground(th.BorderFocused)) {
		t.Fatal("sidebar title must show 4 nodes in visual mode")
	}
	tt.screen.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Selected (3)", foreground(th.BorderFocused)) {
		t.Fatal("Esc in visual mode must abort only the unconfirmed range and keep 3 confirmed nodes")
	}

	// Press 'd' (disable) -> disables svca, svcb, svcd (NOT svcc) and clears all selections
	tt.screen.InjectKey(tcell.KeyRune, 'd', tcell.ModNone)

	if !tt.waitForCell(t, "Service managers", foreground(th.BorderFocused)) {
		t.Fatal("sidebar title must return to normal after executing an action")
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		if svca.GetStatus() == status.Disabled && svcb.GetStatus() == status.Disabled && svcd.GetStatus() == status.Disabled {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("selected services were not disabled: a=%s b=%s c=%s d=%s",
				svca.GetStatus(), svcb.GetStatus(), svcc.GetStatus(), svcd.GetStatus())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if svcc.GetStatus() != status.None {
		t.Errorf("unselected svcc status = %s, want None", svcc.GetStatus())
	}
}

func TestVisualMode_EscapeOutsideVisualModeClearsAllSelections(t *testing.T) {
	tt := newTestTui(t)
	tt.addServices(t, "/a.yaml", "/b.yaml")

	// Select svca with Space (moves to svcb)
	tt.screen.InjectKey(tcell.KeyRune, ' ', tcell.ModNone)
	if !tt.waitForCell(t, "Selected (1)", foreground(tt.config.Theme.BorderFocused)) {
		t.Fatal("Space must select svca")
	}

	// Press Esc outside visual mode -> clears all selections
	tt.screen.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Service managers", foreground(tt.config.Theme.BorderFocused)) {
		t.Fatal("Esc outside visual mode must clear all selections")
	}

	// Confirm service status is unchanged (None)
	if !tt.waitForCell(t, status.None.String(), foreground(tt.config.Theme.StatusColor(status.None))) {
		t.Fatal("unselected service status must return to status color")
	}
}
