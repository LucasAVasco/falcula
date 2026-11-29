// Package logpreview implements the log preview widget
package logpreview

import (
	"fmt"
	"io"
	"sync"

	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/app"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/keybinds"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/theme"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Preview is a widget that shows the logs. Supports both TUI and raw stdout mode
type Preview struct {
	mutex           sync.Mutex
	theme           *theme.Theme
	keyBindsHandler *keybinds.Handler
	textView        *tview.TextView
	ansiConverter   io.Writer // Convert ANSI escape sequences to the color tags supported by `tview` and write to the text view
}

// Creates a new log preview.
//
// The widget is a text view with the provided title.
//
// You can set the maximum number of lines of the text view with `maxLines`.
func New(app *app.App, title string, maxLines int, th *theme.Theme) *Preview {
	p := Preview{theme: th}

	// Text view creation and configuration
	p.textView = tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetScrollable(true).SetMaxLines(maxLines).
		SetChangedFunc(func() {
			app.Draw()
		})
	p.textView.SetBorder(true).SetTitle(title)
	th.FocusBorder(p.textView.Box)

	// Starts with the cursor at the end
	p.textView.ScrollToEnd()

	// Writer that automatically convert ANSI escape sequences to the color tags supported by `tview`
	p.ansiConverter = tview.ANSIWriter(p.textView)

	p.setKeyBinds()

	return &p
}

// GetPrimitive returns the primitive of the widget (used to include it in another widget). This function must not be called if outputting
// to the standard output (raw stdout mode)
func (p *Preview) GetPrimitive() tview.Primitive {
	return p.textView
}

// Appends logs to the preview.
//
// This function is thread-safe.
func (p *Preview) Append(logs ...any) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	// Outputs the logs to the text view
	fmt.Fprint(p.ansiConverter, logs...)
}

// Implements the `io.Writer` interface
func (p *Preview) Write(b []byte) (n int, err error) {
	p.Append(string(b))
	return len(b), nil
}

func (p *Preview) WriteError(errToWrite error) (n int, err error) {
	message := errToWrite.Error()
	p.Append(theme.ColorizeANSI(message, p.theme.Error), "\n")
	return len(message), nil
}

func (p *Preview) halfPageHeight() int {
	_, _, _, height := p.textView.GetInnerRect()
	return max(height/2, 1)
}

func (p *Preview) ScrollDown() {
	row, col := p.textView.GetScrollOffset()
	p.textView.ScrollTo(row+p.halfPageHeight(), col)
}

func (p *Preview) ScrollUp() {
	row, col := p.textView.GetScrollOffset()
	p.textView.ScrollTo(max(row-p.halfPageHeight(), 0), col)
}

func (p *Preview) ScrollToBeginning() {
	p.textView.ScrollToBeginning()
}

func (p *Preview) ScrollToEnd() {
	p.textView.ScrollToEnd()
}

func (p *Preview) setKeyBinds() {
	p.keyBindsHandler = keybinds.NewHandler("Log previews")
	p.keyBindsHandler.AddKeyBinds([]*keybinds.KeyBind{
		{Key: tcell.KeyCtrlD, Desc: "Scroll down half a page", Bind: p.ScrollDown},
		{Key: tcell.KeyCtrlU, Desc: "Scroll up half a page", Bind: p.ScrollUp},
		{Rune: 'g', Desc: "Scroll to the top", Bind: p.ScrollToBeginning},
		{Rune: 'G', Desc: "Scroll to the bottom", Bind: p.ScrollToEnd},
	})
	p.textView.SetInputCapture(p.keyBindsHandler.GetInputCaptureFunction())
}

func (p *Preview) GetKeyBindsHandler() *keybinds.Handler {
	return p.keyBindsHandler
}
