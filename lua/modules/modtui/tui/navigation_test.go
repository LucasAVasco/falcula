package tui

import (
	"fmt"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestNavigation_TabCyclesFocusAndHelpRestoresFocus(t *testing.T) {
	th := testTheme(t)
	tt := newTestTuiWithTheme(t, th)

	// Initial focus: Sidebar
	if !tt.waitForCell(t, "Service managers", foreground(th.BorderFocused)) {
		t.Fatal("sidebar must be focused initially")
	}

	// Tab -> Services logs
	tt.screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Services logs", foreground(th.BorderFocused)) {
		t.Fatal("Tab must move focus from sidebar to Services logs")
	}
	if !tt.waitForCell(t, "Service managers", foreground(th.Title)) {
		t.Fatal("sidebar title must use unfocused color after Tab")
	}

	// Open and close Help while Services logs is focused -> focus must return to Services logs
	tt.screen.InjectKey(tcell.KeyRune, '?', tcell.ModNone)
	tt.waitForPage(t, helpPageName)
	tt.screen.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	tt.waitForPage(t, mainPageName)
	if !tt.waitForCell(t, "Services logs", foreground(th.BorderFocused)) {
		t.Fatal("closing help must restore focus to Services logs")
	}

	// Tab -> Debug logs
	tt.screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Debug logs", foreground(th.BorderFocused)) {
		t.Fatal("second Tab must move focus to Debug logs")
	}

	// Tab -> wraps back to Sidebar
	tt.screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Service managers", foreground(th.BorderFocused)) {
		t.Fatal("third Tab must wrap focus back to Sidebar")
	}

	// Shift+Tab (Backtab) -> Debug logs
	tt.screen.InjectKey(tcell.KeyBacktab, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Debug logs", foreground(th.BorderFocused)) {
		t.Fatal("Backtab must move focus backward to Debug logs")
	}
}

func TestNavigation_SidebarTopBottomAndHalfPageDoNotScrollLogs(t *testing.T) {
	tt := newTestTui(t)
	addNamedServices(t, tt, "svca", "svcb", "svcc", "svcd")

	// Fill Services logs with enough lines to scroll (stays at bottom initially)
	for i := 1; i <= 60; i++ {
		tt.mainPage.ServiceLogs.Append(fmt.Sprintf("svc-line-%02d\n", i))
	}
	if !tt.waitForCell(t, "svc-line-60", func(tcell.Style) bool { return true }) {
		t.Fatal("Services logs must show the last line initially")
	}

	// Pressing 'g' in Sidebar moves Sidebar cursor to root (top) and does NOT scroll Services logs to top
	tt.screen.InjectKey(tcell.KeyRune, 'g', tcell.ModNone)
	if !tt.waitForCell(t, "Service managers", func(style tcell.Style) bool { return style == tt.config.Theme.SelectionStyle() }) {
		t.Fatal("'g' in Sidebar must move cursor to the root node")
	}
	if !tt.waitForCell(t, "svc-line-60", func(tcell.Style) bool { return true }) {
		t.Fatal("'g' in Sidebar must not scroll Services logs away from the bottom")
	}

	// Pressing 'G' in Sidebar moves Sidebar cursor to svcd (bottom)
	tt.screen.InjectKey(tcell.KeyRune, 'G', tcell.ModNone)
	if !tt.waitForCell(t, "svcd", func(style tcell.Style) bool { return style == tt.config.Theme.SelectionStyle() }) {
		t.Fatal("'G' in Sidebar must move cursor to the bottom node")
	}

	// Pressing Ctrl+U then Ctrl+D in Sidebar moves cursor up and down
	tt.screen.InjectKey(tcell.KeyCtrlU, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Service managers", func(style tcell.Style) bool { return style == tt.config.Theme.SelectionStyle() }) {
		t.Fatal("Ctrl+U in Sidebar must move cursor upward")
	}
	tt.screen.InjectKey(tcell.KeyCtrlD, 0, tcell.ModNone)
	if !tt.waitForCell(t, "svcd", func(style tcell.Style) bool { return style == tt.config.Theme.SelectionStyle() }) {
		t.Fatal("Ctrl+D in Sidebar must move cursor downward")
	}
}

func TestNavigation_LogPreviewScrollKeybinds(t *testing.T) {
	tt := newTestTui(t)

	// Populate both log panels with 60 lines each
	for i := 1; i <= 60; i++ {
		tt.mainPage.ServiceLogs.Append(fmt.Sprintf("svc-line-%02d\n", i))
		tt.mainPage.DebugLogs.Append(fmt.Sprintf("dbg-line-%02d\n", i))
	}
	if !tt.waitForCell(t, "svc-line-60", func(tcell.Style) bool { return true }) {
		t.Fatal("Services logs must start at the bottom")
	}
	if !tt.waitForCell(t, "dbg-line-60", func(tcell.Style) bool { return true }) {
		t.Fatal("Debug logs must start at the bottom")
	}

	// Focus Services logs with Tab
	tt.screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Services logs", foreground(tt.config.Theme.BorderFocused)) {
		t.Fatal("Services logs must be focused")
	}

	// 'g' scrolls Services logs to top (Debug logs stays at bottom)
	tt.screen.InjectKey(tcell.KeyRune, 'g', tcell.ModNone)
	if !tt.waitForCell(t, "svc-line-01", func(tcell.Style) bool { return true }) {
		t.Fatal("'g' in Services logs must scroll to the top")
	}
	if !tt.waitForCell(t, "dbg-line-60", func(tcell.Style) bool { return true }) {
		t.Fatal("'g' in Services logs must not affect Debug logs")
	}

	// Ctrl+D scrolls Services logs downward away from line 01
	tt.screen.InjectKey(tcell.KeyCtrlD, 0, tcell.ModNone)
	if !tt.waitForCell(t, "svc-line-10", func(tcell.Style) bool { return true }) {
		t.Fatal("Ctrl+D in Services logs must scroll downward")
	}

	// Ctrl+U scrolls Services logs back up to line 01
	tt.screen.InjectKey(tcell.KeyCtrlU, 0, tcell.ModNone)
	if !tt.waitForCell(t, "svc-line-01", func(tcell.Style) bool { return true }) {
		t.Fatal("Ctrl+U in Services logs must scroll upward")
	}

	// 'G' scrolls Services logs to bottom
	tt.screen.InjectKey(tcell.KeyRune, 'G', tcell.ModNone)
	if !tt.waitForCell(t, "svc-line-60", func(tcell.Style) bool { return true }) {
		t.Fatal("'G' in Services logs must scroll to the bottom")
	}

	// Tab to Debug logs and verify 'g' and 'G' work there independently
	tt.screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	if !tt.waitForCell(t, "Debug logs", foreground(tt.config.Theme.BorderFocused)) {
		t.Fatal("Debug logs must be focused")
	}
	tt.screen.InjectKey(tcell.KeyRune, 'g', tcell.ModNone)
	if !tt.waitForCell(t, "dbg-line-01", func(tcell.Style) bool { return true }) {
		t.Fatal("'g' in Debug logs must scroll to the top")
	}
	tt.screen.InjectKey(tcell.KeyRune, 'G', tcell.ModNone)
	if !tt.waitForCell(t, "dbg-line-60", func(tcell.Style) bool { return true }) {
		t.Fatal("'G' in Debug logs must scroll to the bottom")
	}
}
