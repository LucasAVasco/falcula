package sidebar

import (
	"slices"
	"testing"

	"github.com/LucasAVasco/falcula/internal/testutil/testservice"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/app"
	"github.com/LucasAVasco/falcula/lua/modules/modtui/tui/theme"
	"github.com/LucasAVasco/falcula/service/enhanced"
	"github.com/LucasAVasco/falcula/service/manager"

	"github.com/rivo/tview"
)

type visualFixture struct {
	sidebar *Sidebar
	manA    *manager.Manager
	manB    *manager.Manager
	svcA1   *enhanced.EnhancedService
	svcA2   *enhanced.EnhancedService
	svcB1   *enhanced.EnhancedService
	svcB2   *enhanced.EnhancedService
}

func newVisualFixture(t *testing.T) *visualFixture {
	t.Helper()

	s := New(app.Extend(tview.NewApplication()), "", theme.Default())
	manA := manager.New("manA")
	manB := manager.New("manB")
	for _, man := range []*manager.Manager{manA, manB} {
		if err := s.AddManager(man); err != nil {
			t.Fatal(err)
		}
	}

	addSvc := func(man *manager.Manager, name, file string) *enhanced.EnhancedService {
		svc := man.AddService(&serviceWithFile{Service: &testservice.Service{Name: name}, file: file}, nil)
		if err := s.AddService(man, svc); err != nil {
			t.Fatal(err)
		}
		return svc
	}

	return &visualFixture{
		sidebar: s,
		manA:    manA,
		manB:    manB,
		svcA1:   addSvc(manA, "svcA1", "/a1.yaml"),
		svcA2:   addSvc(manA, "svcA2", "/a2.yaml"),
		svcB1:   addSvc(manB, "svcB1", "/b1.yaml"),
		svcB2:   addSvc(manB, "svcB2", ""),
	}
}

func (f *visualFixture) nodeOf(t *testing.T, ref any) *tview.TreeNode {
	t.Helper()
	if ref == nil {
		return f.sidebar.root
	}
	var found *tview.TreeNode
	f.sidebar.root.Walk(func(node, _ *tview.TreeNode) bool {
		if node.GetReference() == ref {
			found = node
			return false
		}
		return true
	})
	if found == nil {
		t.Fatalf("node for %v not found", ref)
	}
	return found
}

func (f *visualFixture) moveTo(t *testing.T, ref any) {
	t.Helper()
	node := f.nodeOf(t, ref)
	f.sidebar.tree.SetCurrentNode(node)
	f.sidebar.onSelectionChanged(node)
}

func targetRefs(nodes []*tview.TreeNode) []any {
	refs := make([]any, len(nodes))
	for i, n := range nodes {
		refs[i] = n.GetReference()
	}
	return refs
}

func TestVisualMode_RangeSelectionDownAndUp(t *testing.T) {
	f := newVisualFixture(t)

	// Downward range: svcA1 -> svcA2
	f.moveTo(t, f.svcA1)
	f.sidebar.toggleVisualMode()
	if !f.sidebar.isVisualMode() {
		t.Fatal("expected visual mode to be active")
	}
	f.moveTo(t, f.svcA2)

	targets := f.sidebar.takeActionTargets()
	want := []any{f.svcA1, f.svcA2}
	if !slices.Equal(targetRefs(targets), want) {
		t.Errorf("downward targets = %v, want %v", targetRefs(targets), want)
	}
	if f.sidebar.isVisualMode() {
		t.Error("takeActionTargets must exit visual mode")
	}

	// Upward range: svcA2 -> svcA1
	f.moveTo(t, f.svcA2)
	f.sidebar.toggleVisualMode()
	f.moveTo(t, f.svcA1)

	targets = f.sidebar.takeActionTargets()
	if !slices.Equal(targetRefs(targets), want) {
		t.Errorf("upward targets = %v, want %v", targetRefs(targets), want)
	}
}

func TestVisualMode_AppendSeparatedRegionsWithEnter(t *testing.T) {
	f := newVisualFixture(t)

	// Select first region: svcA1..svcA2, confirm with Enter
	f.moveTo(t, f.svcA1)
	f.sidebar.toggleVisualMode()
	f.moveTo(t, f.svcA2)
	f.sidebar.confirmVisualSelection()
	if f.sidebar.isVisualMode() {
		t.Fatal("Enter must exit visual mode")
	}

	// Select second separated region: svcB2, confirm with Enter
	f.moveTo(t, f.svcB2)
	f.sidebar.toggleVisualMode()
	f.sidebar.confirmVisualSelection()

	// Move cursor away (to svcB1) and execute action outside visual mode -> should run only on confirmed nodes
	f.moveTo(t, f.svcB1)
	targets := f.sidebar.takeActionTargets()
	want := []any{f.svcA1, f.svcA2, f.svcB2}
	if !slices.Equal(targetRefs(targets), want) {
		t.Errorf("confirmed targets = %v, want %v", targetRefs(targets), want)
	}

	// Selection must be cleared after action; next action runs on cursor only
	nextTargets := f.sidebar.takeActionTargets()
	if !slices.Equal(targetRefs(nextTargets), []any{f.svcB1}) {
		t.Errorf("post-action targets = %v, want [%v]", targetRefs(nextTargets), f.svcB1)
	}
}

func TestVisualMode_ActionRunsOnConfirmedUnionActiveRange(t *testing.T) {
	f := newVisualFixture(t)

	// Confirm svcA1
	f.moveTo(t, f.svcA1)
	f.sidebar.toggleVisualMode()
	f.sidebar.confirmVisualSelection()

	// Start another visual selection on svcB1..svcB2 and trigger action without pressing Enter
	f.moveTo(t, f.svcB1)
	f.sidebar.toggleVisualMode()
	f.moveTo(t, f.svcB2)

	targets := f.sidebar.takeActionTargets()
	want := []any{f.svcA1, f.svcB1, f.svcB2}
	if !slices.Equal(targetRefs(targets), want) {
		t.Errorf("union targets = %v, want %v", targetRefs(targets), want)
	}
	if f.sidebar.isVisualMode() || len(f.sidebar.confirmedSelection) != 0 {
		t.Error("action must exit visual mode and clear all selections")
	}
}

func TestVisualMode_EscapeBehavior(t *testing.T) {
	f := newVisualFixture(t)

	// Confirm svcA1
	f.moveTo(t, f.svcA1)
	f.sidebar.toggleVisualMode()
	f.sidebar.confirmVisualSelection()

	// Start visual selection on svcB1..svcB2, then press Esc -> aborts only non-confirmed range
	f.moveTo(t, f.svcB1)
	f.sidebar.toggleVisualMode()
	f.moveTo(t, f.svcB2)
	f.sidebar.handleEscape()

	if f.sidebar.isVisualMode() {
		t.Error("Esc in visual mode must exit visual mode")
	}
	if len(f.sidebar.confirmedSelection) != 1 {
		t.Fatalf("confirmed selection count = %d, want 1", len(f.sidebar.confirmedSelection))
	}
	if _, ok := f.sidebar.confirmedSelection[f.nodeOf(t, f.svcA1)]; !ok {
		t.Error("previously confirmed node must be preserved after Esc in visual mode")
	}

	// Press Esc again outside visual mode -> clears all selections
	f.sidebar.handleEscape()
	if len(f.sidebar.confirmedSelection) != 0 {
		t.Errorf("Esc outside visual mode must clear all selections, got %d", len(f.sidebar.confirmedSelection))
	}
}

func TestVisualMode_SpaceTogglesAndMovesDown(t *testing.T) {
	f := newVisualFixture(t)

	// Start on svcA1: Space selects svcA1 and moves to svcA2
	f.moveTo(t, f.svcA1)
	f.sidebar.toggleNodeSelectionAndMoveDown()
	if got := f.sidebar.getCurrentNode().GetReference(); got != f.svcA2 {
		t.Fatalf("cursor after Space = %v, want svcA2", got)
	}

	// Skip svcA2, move to manB, press Space -> selects manB and moves to svcB1
	f.moveTo(t, f.manB)
	f.sidebar.toggleNodeSelectionAndMoveDown()
	if got := f.sidebar.getCurrentNode().GetReference(); got != f.svcB1 {
		t.Fatalf("cursor after second Space = %v, want svcB1", got)
	}

	// Move back to svcA1 and press Space again -> unselects svcA1 and moves to svcA2
	f.moveTo(t, f.svcA1)
	f.sidebar.toggleNodeSelectionAndMoveDown()
	if _, ok := f.sidebar.confirmedSelection[f.nodeOf(t, f.svcA1)]; ok {
		t.Error("second Space on svcA1 must unselect it")
	}

	targets := f.sidebar.takeActionTargets()
	if !slices.Equal(targetRefs(targets), []any{f.manB}) {
		t.Errorf("targets = %v, want [manB]", targetRefs(targets))
	}

	// Space on the last node stays on the last node
	f.moveTo(t, f.svcB2)
	f.sidebar.toggleNodeSelectionAndMoveDown()
	if got := f.sidebar.getCurrentNode().GetReference(); got != f.svcB2 {
		t.Errorf("cursor on last node after Space = %v, want svcB2", got)
	}
}

func TestVisualMode_HierarchyNormalization(t *testing.T) {
	f := newVisualFixture(t)

	// Dragging across manA, svcA1, svcA2, manB, svcB1 -> should deduplicate to [manA, manB]
	f.moveTo(t, f.manA)
	f.sidebar.toggleVisualMode()
	f.moveTo(t, f.svcB1)

	targets := f.sidebar.takeActionTargets()
	want := []any{f.manA, f.manB}
	if !slices.Equal(targetRefs(targets), want) {
		t.Errorf("normalized targets = %v, want %v", targetRefs(targets), want)
	}

	// Dragging from root to svcA2 -> should deduplicate to [root]
	f.moveTo(t, nil)
	f.sidebar.toggleVisualMode()
	f.moveTo(t, f.svcA2)

	targets = f.sidebar.takeActionTargets()
	if len(targets) != 1 || targets[0] != f.sidebar.root {
		t.Errorf("root normalization = %v, want [root]", targets)
	}
}

func TestVisualMode_LnavFilterAndEditorFilesForMultipleNodes(t *testing.T) {
	f := newVisualFixture(t)

	// Select svcA1 and svcB1
	f.moveTo(t, f.svcA1)
	f.sidebar.toggleNodeSelectionAndMoveDown()
	f.moveTo(t, f.svcB1)
	f.sidebar.toggleNodeSelectionAndMoveDown()

	targets := f.sidebar.takeActionTargets()

	if got, want := f.sidebar.lnavFilterForNodes(targets), ":log_hostname == 'svcA1' or :log_hostname == 'svcB1'"; got != want {
		t.Errorf("lnavFilterForNodes = %q, want %q", got, want)
	}

	files, err := f.sidebar.filesOfNodes(targets)
	if err != nil || !slices.Equal(files, []string{"/a1.yaml", "/b1.yaml"}) {
		t.Errorf("filesOfNodes = %q, %v; want [/a1.yaml /b1.yaml]", files, err)
	}

	// Root returns empty Lnav filter (all logs)
	if got := f.sidebar.lnavFilterForNodes([]*tview.TreeNode{f.sidebar.root}); got != "" {
		t.Errorf("lnavFilterForNodes(root) = %q, want empty", got)
	}

	// Spaces in service names are replaced with underscores in Lnav filters
	spacedSvc := f.manA.AddService(&testservice.Service{Name: "my web service"}, nil)
	if got, want := serviceLnavFilter(spacedSvc), ":log_hostname == 'my_web_service'"; got != want {
		t.Errorf("serviceLnavFilter(spaced) = %q, want %q", got, want)
	}
}

func TestVisualMode_RemovingNodeCleansUpSelection(t *testing.T) {
	f := newVisualFixture(t)

	// Select svcA1 as anchor in visual mode and confirm svcA2
	f.moveTo(t, f.svcA2)
	f.sidebar.toggleNodeSelectionAndMoveDown()
	f.moveTo(t, f.svcA1)
	f.sidebar.toggleVisualMode()

	// Removing svcA1 (the visual anchor) must exit visual mode
	if err := f.sidebar.RemoveService(f.manA, f.svcA1); err != nil {
		t.Fatal(err)
	}
	if f.sidebar.isVisualMode() {
		t.Error("removing visual anchor must exit visual mode")
	}

	// Removing manA must remove svcA2 from confirmedSelection
	if err := f.sidebar.RemoveManager(f.manA); err != nil {
		t.Fatal(err)
	}
	if len(f.sidebar.confirmedSelection) != 0 {
		t.Errorf("removing manager must clean up child selections, got %d", len(f.sidebar.confirmedSelection))
	}
}

func TestNavigation_TopBottomAndHalfPageScroll(t *testing.T) {
	f := newVisualFixture(t)
	f.sidebar.tree.SetRect(0, 0, 30, 8) // inner height = 6, half-page = 3

	// Visible order: root, manA, svcA1, svcA2, manB, svcB1, svcB2
	f.sidebar.goToBottom()
	if got := f.sidebar.getCurrentNode().GetReference(); got != f.svcB2 {
		t.Fatalf("goToBottom cursor = %v, want svcB2", got)
	}

	f.sidebar.scrollUp() // 3 steps up: svcB2 -> svcB1 -> manB -> svcA2
	if got := f.sidebar.getCurrentNode().GetReference(); got != f.svcA2 {
		t.Fatalf("scrollUp cursor = %v, want svcA2", got)
	}

	f.sidebar.goToTop()
	if got := f.sidebar.getCurrentNode(); got != f.sidebar.root {
		t.Fatalf("goToTop cursor = %v, want root", got)
	}

	f.sidebar.scrollDown() // 3 steps down: root -> manA -> svcA1 -> svcA2
	if got := f.sidebar.getCurrentNode().GetReference(); got != f.svcA2 {
		t.Fatalf("scrollDown cursor = %v, want svcA2", got)
	}
}
