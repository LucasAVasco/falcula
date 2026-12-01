package tui

import "github.com/LucasAVasco/falcula/lua/modules/modtui/tui/argsview"

func (t *Tui) getArgsView() *argsview.ArgsView {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	return t.argsView
}

// SetCurrentScriptArgs sets the current command arguments. This value is displayed in the arguments view
func (t *Tui) SetCurrentScriptArgs(args []string) {
	if av := t.getArgsView(); av != nil {
		av.SetCurrentArgs(args)
	}
}

// SetAvailableScriptArgs sets the available command arguments. This value is displayed in the arguments view
func (t *Tui) SetAvailableScriptArgs(args [][]string) {
	if av := t.getArgsView(); av != nil {
		av.SetAvailableArgs(args)
	}
}
