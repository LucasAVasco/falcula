package sidebar

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/LucasAVasco/falcula/logfile"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/keybinds"
	"github.com/LucasAVasco/falcula/service/enhanced"
	"github.com/LucasAVasco/falcula/service/manager"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type nodeHandlers struct {
	OnManager func(man *manager.Manager) error
	OnService func(man *manager.Manager, svc *enhanced.EnhancedService) error
	OnElse    func() error
}

// executeFunctionOnNode executes a function on a single node. The node can be a manager, a service, or neither. The callback is
// executed based on the node type.
//
// If the node is neither a manager nor a service, `OnElse` is executed. If it is not set, `OnManager` is executed on each manager
func (s *Sidebar) executeFunctionOnNode(node *tview.TreeNode, handlers *nodeHandlers) error {
	if node == nil {
		return nil
	}
	nodeReference := node.GetReference()

	// Node is a manager
	if man, ok := nodeReference.(*manager.Manager); ok {
		if handlers.OnManager == nil {
			return nil
		}

		return handlers.OnManager(man)
	}

	// Node is a service
	if svc, ok := nodeReference.(*enhanced.EnhancedService); ok {
		if handlers.OnService == nil {
			return nil
		}

		return handlers.OnService(s.parentManagerOf(node), svc)
	}

	// Node is neither a manager nor a service
	if handlers.OnElse != nil {
		return handlers.OnElse()
	}

	if handlers.OnManager != nil {
		for _, child := range s.root.GetChildren() {
			if man, ok := child.GetReference().(*manager.Manager); ok {
				err := handlers.OnManager(man)
				if err != nil {
					return fmt.Errorf("error handling manager '%s': %w", man.GetName(), err)
				}
			}
		}
	}

	return nil
}

// executeFunctionOnNodes executes the handlers on each target node, joining any errors
func (s *Sidebar) executeFunctionOnNodes(nodes []*tview.TreeNode, handlers *nodeHandlers) error {
	var errs []error
	for _, node := range nodes {
		if err := s.executeFunctionOnNode(node, handlers); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// serviceLnavFilter returns the Lnav filter expression that matches the logs of a service
func serviceLnavFilter(svc *enhanced.EnhancedService) string {
	return fmt.Sprintf(":log_hostname == '%s'", logfile.SanitizeHostname(svc.GetName()))
}

// lnavFilterForNodes returns the combined Lnav filter expression for all target nodes, or an empty string if all logs should be shown
func (s *Sidebar) lnavFilterForNodes(nodes []*tview.TreeNode) string {
	var filters []string
	appendFilter := func(svc *enhanced.EnhancedService) {
		f := serviceLnavFilter(svc)
		if !slices.Contains(filters, f) {
			filters = append(filters, f)
		}
	}

	for _, node := range nodes {
		if node == nil {
			continue
		}
		switch ref := node.GetReference().(type) {
		case *manager.Manager:
			for _, svc := range ref.GetServices() {
				appendFilter(svc)
			}
		case *enhanced.EnhancedService:
			appendFilter(ref)
		default:
			return ""
		}
	}

	return strings.Join(filters, " or ")
}

// openSelectedNodesInLnav opens the log file in `Lnav` filtered by all selected nodes (or the current node)
func (s *Sidebar) openSelectedNodesInLnav() {
	targets := s.takeActionTargets()
	filter := s.lnavFilterForNodes(targets)

	var err error
	s.app.Suspend(func() {
		err = s.openLogFileInLnav(filter)
	})

	if err != nil {
		s.OnError(fmt.Errorf("error opening log file in Lnav: %w", err))
	}
}

// handleEnter confirms the active visual selection if in visual mode, or opens the selected nodes in Lnav otherwise
func (s *Sidebar) handleEnter() {
	if s.isVisualMode() {
		s.confirmVisualSelection()
		return
	}
	s.openSelectedNodesInLnav()
}

// openLogFileInLessSuspended opens the log file in `less`, suspending the text user interface while it runs
func (s *Sidebar) openLogFileInLessSuspended() {
	s.clearSelection()

	var err error
	s.app.Suspend(func() {
		err = s.openLogFileInLess()
	})

	if err != nil {
		s.OnError(fmt.Errorf("error opening log file in less: %w", err))
	}
}

// nodeActionKeyBind creates a key bind that snapshots the selected nodes (clearing visual mode/selection immediately on the UI
// thread) and asynchronously executes the handlers on them. Errors are reported with the `errPrefix` message
func (s *Sidebar) nodeActionKeyBind(key rune, desc, errPrefix string, handlers *nodeHandlers) *keybinds.KeyBind {
	return &keybinds.KeyBind{
		Rune: key,
		Desc: desc,
		Bind: func() {
			targets := s.takeActionTargets()
			go func() {
				err := s.executeFunctionOnNodes(targets, handlers)
				if err != nil {
					s.OnError(fmt.Errorf("%s: %w", errPrefix, err))
				}
			}()
		},
	}
}

// restartHandlers returns the handlers that restart the current node
func restartHandlers(force bool) *nodeHandlers {
	return &nodeHandlers{
		OnManager: func(man *manager.Manager) error {
			return man.Restart(force, nil)
		},
		OnService: func(man *manager.Manager, svc *enhanced.EnhancedService) error {
			_, err := svc.Restart(force)
			return err
		},
	}
}

// stopHandlers returns the handlers that stop (or abort the preparation of) the current node
func stopHandlers(force bool) *nodeHandlers {
	return &nodeHandlers{
		OnManager: func(man *manager.Manager) error {
			return man.AbortPrepareOrStop(force, nil).Wait()
		},
		OnService: func(man *manager.Manager, svc *enhanced.EnhancedService) error {
			_, err := svc.AbortPrepareOrStop(force)
			return err
		},
	}
}

// deleteHandlers returns the handlers that delete the current node from its manager and from the side bar
func (s *Sidebar) deleteHandlers(force bool) *nodeHandlers {
	return &nodeHandlers{
		OnManager: func(man *manager.Manager) error {
			err := man.RemoveServices(man.GetServices(), force, nil)
			if err != nil {
				return fmt.Errorf("error removing services from manager: %w", err)
			}

			err = s.RemoveManager(man)
			if err != nil {
				return fmt.Errorf("error removing manager from sidebar: %w", err)
			}

			return nil
		},
		OnService: func(man *manager.Manager, svc *enhanced.EnhancedService) error {
			err := man.RemoveService(svc, force, nil)
			if err != nil {
				return fmt.Errorf("error removing service from manager: %w", err)
			}

			err = s.RemoveService(man, svc)
			if err != nil {
				return fmt.Errorf("error removing service from sidebar: %w", err)
			}

			return nil
		},
	}
}

// halfPageHeight returns half of the sidebar's inner viewport height (at least 1)
func (s *Sidebar) halfPageHeight() int {
	_, _, _, height := s.tree.GetInnerRect()
	return max(height/2, 1)
}

func (s *Sidebar) scrollDown() {
	s.tree.Move(s.halfPageHeight())
}

func (s *Sidebar) scrollUp() {
	s.tree.Move(-s.halfPageHeight())
}

func (s *Sidebar) goToTop() {
	if count := len(s.visibleNodes()); count > 0 {
		s.tree.Move(-count)
	}
}

func (s *Sidebar) goToBottom() {
	if count := len(s.visibleNodes()); count > 0 {
		s.tree.Move(count)
	}
}

// setKeyBinds sets the key binds for the side bar
func (s *Sidebar) setKeyBinds() {
	s.keyBindsHandler = keybinds.NewHandler("Sidebar")
	s.keyBindsHandler.AddKeyBinds([]*keybinds.KeyBind{
		// Navigation
		{Key: tcell.KeyCtrlD, Desc: "Scroll down half a page", Bind: s.scrollDown},
		{Key: tcell.KeyCtrlU, Desc: "Scroll up half a page", Bind: s.scrollUp},
		{Rune: 'g', Desc: "Go to the top", Bind: s.goToTop},
		{Rune: 'G', Desc: "Go to the bottom", Bind: s.goToBottom},

		// Visual mode and selection
		{Rune: 'v', Desc: "Start or abort visual mode", Bind: s.toggleVisualMode},
		{Rune: ' ', Desc: "Toggle node selection and move down", Bind: s.toggleNodeSelectionAndMoveDown},
		{Key: tcell.KeyEscape, Desc: "Abort visual selection or clear selected nodes", Bind: s.handleEscape},

		// Open selected/current node(s)
		{Key: tcell.KeyEnter, Desc: "Confirm visual selection or open in Lnav", Bind: s.handleEnter},
		{Rune: 'l', Desc: "Open log file in Less", Bind: s.openLogFileInLessSuspended},
		{Rune: 'L', Desc: "Open selected/current node(s) in Lnav", Bind: s.openSelectedNodesInLnav},
		{Rune: 'o', Desc: "Open the file(s) of the selected/current node(s) in the editor ($VISUAL or $EDITOR)", Bind: s.openSelectedNodesFiles},

		// Restart
		s.nodeActionKeyBind('r', "Restart current node", "error restarting service", restartHandlers(false)),
		s.nodeActionKeyBind('R', "Restart current node (force)", "error restarting service", restartHandlers(true)),

		// Stop
		s.nodeActionKeyBind('s', "Stop or abort prepare current node", "error stopping service", stopHandlers(false)),
		s.nodeActionKeyBind('S', "Stop or abort prepare current node (force)", "error stopping service", stopHandlers(true)),

		// Delete
		s.nodeActionKeyBind('x', "Delete service", "error deleting service", s.deleteHandlers(false)),
		s.nodeActionKeyBind('X', "Delete service (force deletion)", "error deleting service", s.deleteHandlers(true)),

		// Disable and enable
		s.nodeActionKeyBind('d', "Disable service (must be enabled to be started)", "error disabling service", &nodeHandlers{
			OnManager: func(man *manager.Manager) error {
				return man.Disable(nil).Wait()
			},
			OnService: func(man *manager.Manager, svc *enhanced.EnhancedService) error {
				return svc.Disable()
			},
		}),
		s.nodeActionKeyBind('e', "Enable service", "error enabling service", &nodeHandlers{
			OnManager: func(man *manager.Manager) error {
				return man.Enable(nil).Wait()
			},
			OnService: func(man *manager.Manager, svc *enhanced.EnhancedService) error {
				return svc.Enable()
			},
		}),
	})

	// Adds the key binds to the tree
	s.tree.SetInputCapture(s.keyBindsHandler.GetInputCaptureFunction())
}

func (s *Sidebar) GetKeyBindsHandler() *keybinds.Handler {
	return s.keyBindsHandler
}
