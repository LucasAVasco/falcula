package mainpage

import (
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/keybinds"

	"github.com/gdamore/tcell/v2"
)

func (m *MainPage) setMainPageKeyBinds() {
	m.keyBindsHandler = keybinds.NewHandler("Main page")
	m.keyBindsHandler.AddChildHandler(m.SideBar.GetKeyBindsHandler())
	m.keyBindsHandler.AddChildHandler(m.ServiceLogs.GetKeyBindsHandler())

	m.keyBindsHandler.AddKeyBinds([]*keybinds.KeyBind{
		// Exit
		{
			Rune: 'q',
			Desc: "Exit (switch to raw output mode or quit falcula)",
			Bind: func() { m.OnExit() },
		},
		// Focus navigation
		{
			Key:  tcell.KeyTab,
			Desc: "Switch to the next panel",
			Bind: func() { m.cycleFocus(1) },
		},
		{
			Key:  tcell.KeyBacktab,
			Desc: "Switch to the previous panel",
			Bind: func() { m.cycleFocus(-1) },
		},
		// Other pages
		{
			Rune: 'a',
			Desc: "Open arguments page",
			Bind: func() { m.OnFocusArgs() },
		},
		// Help menu
		{
			Rune: '?',
			Desc: "Open the help menu",
			Bind: func() {
				previousFocus := m.app.GetFocus()
				m.help.Open(m.keyBindsHandler, func() {
					if previousFocus != nil {
						m.app.SetFocus(previousFocus)
					} else {
						m.SideBar.SetFocus()
					}
				})
			},
		},
	})

	m.mainFlex.SetInputCapture(m.keyBindsHandler.GetInputCaptureFunction())
}
