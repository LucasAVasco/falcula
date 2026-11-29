// Package mainpage contains the main page widget of the application
package mainpage

import (
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/app"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/help"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/keybinds"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/logpreview"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/sidebar"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/theme"

	"github.com/rivo/tview"
)

// MainPage is the main page widget of the application
type MainPage struct {
	app             *app.App
	keyBindsHandler *keybinds.Handler
	help            *help.HelpWidget

	// User interface

	mainFlex    *tview.Flex
	SideBar     *sidebar.Sidebar
	ServiceLogs *logpreview.Preview
	DebugLogs   *logpreview.Preview

	// Callbacks

	OnFocusArgs func()
	OnExit      func()
}

func New(app *app.App, logFilePath string, help *help.HelpWidget, th *theme.Theme) *MainPage {
	m := MainPage{
		app:  app,
		help: help,

		// Callbacks
		OnFocusArgs: func() {},
		OnExit:      func() {},
	}

	// Main layout
	mainFlex := tview.NewFlex().
		SetDirection(tview.FlexColumn)
	m.mainFlex = mainFlex

	// Side bar
	m.SideBar = sidebar.New(app, logFilePath, th)
	m.SideBar.OnError = func(err error) {
		m.DebugLogs.Append(err, "\n")
	}
	mainFlex.AddItem(m.SideBar.GetPrimitive(), 0, 1, false)

	// Flex with the logs preview (service logs and debug logs)
	logsFlex := tview.NewFlex().
		SetDirection(tview.FlexRow)
	mainFlex.AddItem(logsFlex, 0, 3, false)

	// Service logs
	m.ServiceLogs = logpreview.New(app, "Services logs", 100, th)
	logsFlex.AddItem(m.ServiceLogs.GetPrimitive(), 0, 2, false)

	// Debug logs
	m.DebugLogs = logpreview.New(app, "Debug logs", 100, th)
	logsFlex.AddItem(m.DebugLogs.GetPrimitive(), 0, 1, false)

	// Key binds
	m.setMainPageKeyBinds()

	return &m
}

// GetPrimitive returns the primitive of the widget (used to include it in another widget). This function must not be called if outputting
// to the standard output (raw stdout mode)
func (m *MainPage) GetPrimitive() tview.Primitive {
	return m.mainFlex
}

// focusWidgets returns the main page panels in focus cycling order
func (m *MainPage) focusWidgets() []tview.Primitive {
	return []tview.Primitive{
		m.SideBar.GetPrimitive(),
		m.ServiceLogs.GetPrimitive(),
		m.DebugLogs.GetPrimitive(),
	}
}

// cycleFocus moves focus forward (delta > 0) or backward (delta < 0) among the main page panels
func (m *MainPage) cycleFocus(delta int) {
	widgets := m.focusWidgets()
	current := m.app.GetFocus()
	index := -1
	for i, w := range widgets {
		if w == current {
			index = i
			break
		}
	}

	next := 0
	if index >= 0 {
		next = (index + delta + len(widgets)) % len(widgets)
	}
	m.app.SetFocus(widgets[next])
}
