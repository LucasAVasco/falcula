package tui

// SetCurrentScriptArgs sets the current command arguments. This value is displayed in the arguments view
func (t *Tui) SetCurrentScriptArgs(args []string) {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	if t.argsView == nil {
		return
	}
	t.argsView.SetCurrentArgs(args)
}

// SetAvailableScriptArgs sets the available command arguments. This value is displayed in the arguments view
func (t *Tui) SetAvailableScriptArgs(args [][]string) {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	if t.argsView == nil {
		return
	}
	t.argsView.SetAvailableArgs(args)
}
