package sidebar

import (
	"fmt"
	"slices"

	"github.com/LucasAVasco/falcula/service/enhanced"
	"github.com/LucasAVasco/falcula/service/manager"

	"github.com/rivo/tview"
)

const sidebarTitle = "Service managers"

// visibleNodes returns the visible nodes of the tree in display order, matching tview.TreeView's traversal
func (s *Sidebar) visibleNodes() []*tview.TreeNode {
	var nodes []*tview.TreeNode
	s.root.Walk(func(node, _ *tview.TreeNode) bool {
		nodes = append(nodes, node)
		return node.IsExpanded()
	})
	return nodes
}

// visualRangeNodesLocked returns the contiguous range of visible nodes between the visual anchor and the cursor (inclusive).
// Returns nil if visual mode is not active or either endpoint is not visible
func (s *Sidebar) visualRangeNodesLocked(cursor *tview.TreeNode) []*tview.TreeNode {
	if !s.visualMode || s.visualAnchor == nil || cursor == nil {
		return nil
	}

	nodes := s.visibleNodes()
	start := slices.Index(nodes, s.visualAnchor)
	end := slices.Index(nodes, cursor)
	if start == -1 || end == -1 {
		return nil
	}
	if start > end {
		start, end = end, start
	}

	return nodes[start : end+1]
}

// activeSelectionSetLocked returns the union of all confirmed selected nodes and the current non-confirmed visual range
func (s *Sidebar) activeSelectionSetLocked(cursor *tview.TreeNode) map[*tview.TreeNode]struct{} {
	active := make(map[*tview.TreeNode]struct{}, len(s.confirmedSelection))
	for node := range s.confirmedSelection {
		active[node] = struct{}{}
	}
	for _, node := range s.visualRangeNodesLocked(cursor) {
		active[node] = struct{}{}
	}
	return active
}

// isNodeHighlightedLocked reports whether the node is rendered on a highlight background (either the cursor or visually selected)
func (s *Sidebar) isNodeHighlightedLocked(node *tview.TreeNode) bool {
	if node == nil {
		return false
	}
	if node == s.cursor {
		return true
	}
	if _, ok := s.confirmedSelection[node]; ok {
		return true
	}
	return slices.Contains(s.visualRangeNodesLocked(s.cursor), node)
}

// refreshSelectionVisualsLocked updates the text style and service status text of all nodes and updates the sidebar title
func (s *Sidebar) refreshSelectionVisualsLocked() {
	active := s.activeSelectionSetLocked(s.cursor)

	s.root.Walk(func(node, _ *tview.TreeNode) bool {
		_, isSelected := active[node]
		if isSelected {
			node.SetTextStyle(s.theme.VisualSelectionStyle())
		} else {
			node.SetTextStyle(s.theme.TextStyle())
		}
		s.updateServiceNodeTextLocked(node, isSelected || node == s.cursor)
		return true
	})

	switch {
	case s.visualMode:
		s.tree.SetTitle(fmt.Sprintf("VISUAL (%d)", len(active)))
	case len(active) > 0:
		s.tree.SetTitle(fmt.Sprintf("Selected (%d)", len(active)))
	default:
		s.tree.SetTitle(sidebarTitle)
	}
}

// isVisualMode reports whether the sidebar is currently in visual mode
func (s *Sidebar) isVisualMode() bool {
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()

	return s.visualMode
}

// toggleVisualMode starts visual mode anchored at the current node, or aborts the current non-confirmed visual selection if already
// in visual mode (preserving any previously confirmed selections)
func (s *Sidebar) toggleVisualMode() {
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()

	if s.visualMode {
		s.visualMode = false
		s.visualAnchor = nil
	} else if cursor := s.getCurrentNode(); cursor != nil {
		s.cursor = cursor
		s.visualMode = true
		s.visualAnchor = cursor
	}

	s.refreshSelectionVisualsLocked()
}

// toggleNodeSelectionAndMoveDown toggles whether the current node is in the confirmed selection (exiting visual mode first if active)
// and moves the cursor down to the next node
func (s *Sidebar) toggleNodeSelectionAndMoveDown() {
	s.selectionMu.Lock()
	cursor := s.getCurrentNode()
	if s.visualMode {
		s.visualMode = false
		s.visualAnchor = nil
	}
	if cursor != nil {
		s.cursor = cursor
		if _, exists := s.confirmedSelection[cursor]; exists {
			delete(s.confirmedSelection, cursor)
		} else {
			s.confirmedSelection[cursor] = struct{}{}
		}
	}
	s.refreshSelectionVisualsLocked()
	s.selectionMu.Unlock()

	// Move triggers onSelectionChanged synchronously, so it must be called after releasing selectionMu
	s.tree.Move(1)
}

// confirmVisualSelection merges the active visual range into the confirmed selection and exits visual mode
func (s *Sidebar) confirmVisualSelection() {
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()

	if !s.visualMode {
		return
	}

	cursor := s.getCurrentNode()
	s.cursor = cursor
	for _, node := range s.visualRangeNodesLocked(cursor) {
		s.confirmedSelection[node] = struct{}{}
	}
	s.visualMode = false
	s.visualAnchor = nil
	s.refreshSelectionVisualsLocked()
}

// handleEscape aborts only the current non-confirmed visual range when in visual mode, or clears all confirmed selections when outside
// visual mode
func (s *Sidebar) handleEscape() {
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()

	if s.visualMode {
		s.visualMode = false
		s.visualAnchor = nil
	} else {
		clear(s.confirmedSelection)
	}
	s.refreshSelectionVisualsLocked()
}

// clearSelection exits visual mode and clears all confirmed selections
func (s *Sidebar) clearSelection() {
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()

	s.visualMode = false
	s.visualAnchor = nil
	clear(s.confirmedSelection)
	s.refreshSelectionVisualsLocked()
}

// removeNodesFromSelection removes deleted nodes from the confirmed selection and exits visual mode if the anchor was removed
func (s *Sidebar) removeNodesFromSelection(nodes ...*tview.TreeNode) {
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()

	for _, node := range nodes {
		delete(s.confirmedSelection, node)
		if s.visualAnchor == node {
			s.visualMode = false
			s.visualAnchor = nil
		}
	}
	s.refreshSelectionVisualsLocked()
}

// parentManagerOf returns the manager that owns the service node, or nil if not found.
// Iterates GetChildren() directly instead of TreeNode.Walk because Walk mutates internal TreeNode fields and is not safe to call
// concurrently with TreeView.Draw
func (s *Sidebar) parentManagerOf(target *tview.TreeNode) *manager.Manager {
	for _, manNode := range s.root.GetChildren() {
		if slices.Contains(manNode.GetChildren(), target) {
			man, _ := manNode.GetReference().(*manager.Manager)
			return man
		}
	}
	return nil
}

// normalizeTargetNodes removes redundant descendants from a list of target nodes so actions are not executed twice on the same
// service (Root covers all managers and services; a Manager covers its child services)
func (s *Sidebar) normalizeTargetNodes(targets []*tview.TreeNode) []*tview.TreeNode {
	if len(targets) <= 1 {
		return targets
	}
	if slices.Contains(targets, s.root) {
		return []*tview.TreeNode{s.root}
	}

	selectedManagers := make(map[*manager.Manager]struct{})
	for _, node := range targets {
		if man, ok := node.GetReference().(*manager.Manager); ok {
			selectedManagers[man] = struct{}{}
		}
	}

	normalized := make([]*tview.TreeNode, 0, len(targets))
	for _, node := range targets {
		if _, ok := node.GetReference().(*enhanced.EnhancedService); ok {
			if _, covered := selectedManagers[s.parentManagerOf(node)]; covered {
				continue
			}
		}
		normalized = append(normalized, node)
	}
	return normalized
}

// takeActionTargets returns the normalized target nodes for an action (all active selected nodes if any exist, otherwise the current
// cursor node), exits visual mode, and clears all selections
func (s *Sidebar) takeActionTargets() []*tview.TreeNode {
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()

	cursor := s.getCurrentNode()
	s.cursor = cursor
	active := s.activeSelectionSetLocked(cursor)

	var targets []*tview.TreeNode
	if len(active) == 0 {
		if cursor != nil {
			targets = []*tview.TreeNode{cursor}
		}
	} else {
		s.root.Walk(func(node, _ *tview.TreeNode) bool {
			if _, ok := active[node]; ok {
				targets = append(targets, node)
			}
			return true
		})
	}

	targets = s.normalizeTargetNodes(targets)

	s.visualMode = false
	s.visualAnchor = nil
	clear(s.confirmedSelection)
	s.refreshSelectionVisualsLocked()

	return targets
}
