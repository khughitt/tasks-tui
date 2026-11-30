package ui

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/khughitt/tasks-tui/internal/launch"
	"github.com/khughitt/tasks-tui/internal/tasksctl"
	"github.com/khughitt/tasks-tui/internal/uitest"
)

func treeDetailFake() *fakeRunner {
	f := projectFake()
	f.on("", "tree --project tui", treeFixture())
	for _, id := range []string{treeRoot, treeZ, treeA, treeDeep, treeSolo} {
		f.on("/r/tui", "show "+id, treeShow(id, nil))
	}
	return f
}

func treeShow(id string, extra map[string]any) string {
	return showJSON(tasksctl.Task{ID: id, Title: "Detail for " + id, Status: "todo", Created: "t", Updated: "t",
		Body: "Task body for " + id + strings.Repeat("\n\nScrolling paragraph", 24)}, extra)
}

func treeDetailDriver(t *testing.T, f *fakeRunner, width int) (*uitest.Driver, *projectView, *App) {
	t.Helper()
	env := testEnv(f)
	v := newProjectView(env, "tui")
	app := New(env, Options{Stack: []view{&stubView{name: "Projects"}, v}})
	return uitest.New(t, app, width, 18), v, app
}

func resizeTree(d *uitest.Driver, width int) {
	d.Feed(tea.WindowSizeMsg{Width: width, Height: 18})
}

func TestTreeDetailWidthFocusAndScroll(t *testing.T) {
	f := treeDetailFake()
	d, v, app := treeDetailDriver(t, f, 106)
	d.Expect("0 Tree 4")
	d.ExpectNot("Task body")
	d.Key("j")
	if f.called("@/r/tui show " + treeZ) {
		t.Fatal("narrow browsing read the highlighted task")
	}
	d.Key("l")
	d.Expect("Task [focus]", "Task body for "+treeZ)
	d.ExpectNot("0 Tree 4")
	if app.top() != v || countCalls(f, "@/r/tui show "+treeZ) != 1 {
		t.Fatal("Tree should own its full-screen detail and read it once")
	}

	resizeTree(d, 107)
	d.Expect("Tree", "Task [focus]", "Task body for "+treeZ)
	first := strings.Split(d.Screen(), "\n")[0]
	if left, _, ok := strings.Cut(first, "│"); !ok || lipgloss.Width(left) != 58 || lipgloss.Width(first) != 107 {
		t.Fatalf("split at minimum width: %q", first)
	}
	resizeTree(d, 125)
	first = strings.Split(d.Screen(), "\n")[0]
	if left, _, ok := strings.Cut(first, "│"); !ok || lipgloss.Width(left) != 67 || lipgloss.Width(first) != 125 {
		t.Fatalf("split with spare width: %q", first)
	}
	d.Key("j")
	if v.detail.task.vp.YOffset() != 1 {
		t.Fatalf("detail scroll offset = %d", v.detail.task.vp.YOffset())
	}
	resizeTree(d, 80)
	d.Expect("Task [focus]")
	d.ExpectNot("0 Tree 4")
	resizeTree(d, 125)
	d.Expect("Task [focus]", "0 Tree 4")
	if v.detail.task.vp.YOffset() != 1 || countCalls(f, "@/r/tui show "+treeZ) != 1 {
		t.Fatalf("resize changed detail offset or refetched: %d %v", v.detail.task.vp.YOffset(), f.calls)
	}
	d.Key("h")
	d.Expect("Tree [focus]")
	assertTreeSelection(t, v, treeZ)
	resizeTree(d, 80)
	d.Expect("0 Tree 4")
	d.ExpectNot("Task [focus]")
	resizeTree(d, 125)
	d.Expect("Tree [focus]", "Task body for "+treeZ)
	d.Key("enter")
	d.Key("tab")
	d.Expect("1 Ready 2")
	d.Key("0")
	d.Expect("Tree [focus]")
	d.Key("i")
	d.Key("esc")
	d.Expect("Tree [focus]")
	d.Key("esc")
	d.Expect("view Projects")
}

func TestTreeDetailWidthUsesTheUnfoldedForest(t *testing.T) {
	f := treeDetailFake()
	hidden := treeBranch(treeDeep, "Hidden blocked task")
	hidden["status"] = "blocked"
	f.on("", "tree --project tui", treeJSON(treeBranch(treeRoot, "Parent", treeBranch(treeZ, "Branch", hidden))))
	d, _, _ := treeDetailDriver(t, f, 107)
	d.ExpectNot("│")
	d.Key("j")
	d.Key("z")
	d.Expect(treeDeep)
	if _, _, ok := strings.Cut(strings.Split(d.Screen(), "\n")[0], "│"); ok {
		t.Fatal("unfolding unexpectedly changed the split threshold")
	}
	resizeTree(d, 108)
	d.Expect("Tree [focus]")
	d.Key("/")
	d.Type("Parent")
	d.Key("esc")
	d.Expect("Tree [focus]", "0 Tree 1")
}

func TestTreeDetailDebounceRejectsAbandonedResponses(t *testing.T) {
	f := treeDetailFake()
	park := parkedRow(treeZ, "B", "todo", "/wt/c")
	prime := tasksctl.PrimeResult{Prefix: "tui", Ready: []tasksctl.Row{}, Doing: []tasksctl.Row{}, Parked: []tasksctl.ParkedRow{park}, Warnings: []string{}}
	f.on("", "prime --project tui", prime)
	f.on("/wt/c", "show "+treeZ, treeShow(treeZ, nil))
	d, v, app := treeDetailDriver(t, f, 80)
	app.update(tea.WindowSizeMsg{Width: 120, Height: 18})
	aDelay := v.detail.pending
	if aDelay == nil {
		t.Fatal("wide preview did not debounce")
	}
	_, aCmd := app.update(aDelay)
	aResult := aCmd().(loadMsg)
	app.update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	d.Expect("loading " + treeZ)
	d.ExpectNot("Task body for " + treeRoot)
	if _, cmd := app.update(aDelay); cmd != nil {
		t.Fatal("old debounce issued another request")
	}
	aError := aResult
	aError.err = errors.New("abandoned A error")
	d.Feed(aError)
	d.Feed(aResult)
	d.ExpectNot("abandoned A error")
	d.ExpectNot("Task body for " + treeRoot)

	bDelay := v.detail.pending
	_, bCmd := app.update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if bCmd == nil || v.detail.pending != nil || bDelay == nil {
		t.Fatal("explicit open must replace a pending debounce")
	}
	if _, cmd := app.update(bDelay); cmd != nil {
		t.Fatal("superseded B debounce issued a request")
	}
	for _, key := range []rune{'h', 'l'} {
		if _, cmd := app.update(tea.KeyPressMsg{Code: key, Text: string(key)}); cmd != nil {
			t.Fatalf("reopening an in-flight preview scheduled another request on %c", key)
		}
	}
	d.Run(bCmd)
	d.Expect("Task [focus]", "Task body for "+treeZ)
	d.Key("l")
	d.Key("h")
	d.Key("l")
	if want := []string{"@/r/tui show " + treeRoot, "@/wt/c show " + treeZ}; !slices.Equal(f.writes(), want) {
		t.Fatalf("detail calls = %v, want %v", f.writes(), want)
	}

	_, reload := app.update(tea.KeyPressMsg{Code: tea.KeyF5})
	_, pending := app.update(reload())
	pendingResult := pending().(loadMsg)
	d.Key("1")
	d.Feed(pendingResult)
	d.Expect("1 Ready 2")
	d.ExpectNot("Task body")
	d.ExpectNot("Task [focus]")
	d.Key("0")
	d.Expect("Task body for " + treeRoot)
	app.update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	d.Expect("loading " + treeZ)
	d.ExpectNot("Task body for " + treeRoot)
}

func TestTreeDetailActionsAndRefreshUseSelectedCheckout(t *testing.T) {
	f := treeDetailFake()
	park := parkedRow(treeRoot, "Tree root", "todo", "/wt/c")
	newPark := parkedRow(treeRoot, "Tree root", "doing", "/wt/after")
	prime := tasksctl.PrimeResult{Prefix: "tui", Ready: []tasksctl.Row{}, Doing: []tasksctl.Row{}, Parked: []tasksctl.ParkedRow{park}, Warnings: []string{}}
	f.on("", "prime --project tui", prime)
	f.on("/wt/c", "show "+treeRoot, treeShow(treeRoot, nil))
	extra := map[string]any{"park": newPark.Park, "warnings": []string{"detail warning"}}
	f.on("/wt/after", "show "+treeRoot, treeShow(treeRoot, extra))
	f.on("/wt/c", "start "+treeRoot, `{"id":"`+treeRoot+`","warnings":[]}`)
	d, v, app := treeDetailDriver(t, f, 80)
	_, showBefore := app.update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if showBefore == nil {
		t.Fatal("narrow explicit open did not request detail")
	}
	showResult := showBefore().(loadMsg)
	d.Expect("loading " + treeRoot)
	prime.Parked = []tasksctl.ParkedRow{newPark}
	f.on("", "prime --project tui", prime)
	_, start := app.update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	_, refresh := app.update(start())
	if _, cmd := app.update(refresh()); cmd != nil {
		t.Fatal("matching detail refresh should queue behind the in-flight read")
	}
	if countCalls(f, "@/wt/c start "+treeRoot) != 1 || v.current().Park.Worktree != "/wt/after" {
		t.Fatalf("start or interim target: calls=%v current=%+v", f.calls, v.current())
	}
	d.Feed(showResult)
	d.Expect("Task body for " + treeRoot)
	if countCalls(f, "@/wt/after show "+treeRoot) != 1 || !slices.Contains(v.warnings(), "show "+treeRoot+": detail warning") {
		t.Fatalf("refresh did not use new checkout or keep warnings: %v %v", f.calls, v.warnings())
	}
	d.Key("j")
	oldOffset := v.detail.task.vp.YOffset()
	d.Feed(tickMsg{})
	if countCalls(f, "@/wt/after show "+treeRoot) != 2 || v.detail.task.vp.YOffset() != oldOffset {
		t.Fatal("timer must refresh matching detail without changing scroll")
	}
	var spawned launch.Plan
	app.env.Spawn = func(p launch.Plan) error { spawned = p; return nil }
	chord(t, d, app, "c", "o")
	if spawned.Dir != "/wt/after" {
		t.Fatalf("launch checkout = %q", spawned.Dir)
	}
	d.Key("e")
	if countCalls(f, "@/wt/after show "+treeRoot) != 3 {
		t.Fatalf("edit did not read the focused detail checkout: %v", f.calls)
	}
	d.Key("esc")

	f.on("", "tree --project tui", treeJSON(treeBranch(treeSolo, "New selection")))
	d.Key("f5")
	assertTreeSelection(t, v, treeSolo)
	d.Expect("0 Tree 1")
	d.ExpectNot("Task [focus]")
}

func TestTreeDetailRetryFilterAndDecisionOverlay(t *testing.T) {
	f := treeDetailFake()
	f.on("/r/tui", "show "+treeRoot, &tasksctl.Error{Kind: "io", Detail: "detail temporarily unavailable"})
	d, v, app := treeDetailDriver(t, f, 120)
	d.Expect("detail temporarily unavailable")
	d.Key("l")
	d.Expect("Task [focus]", treeRoot, "detail temporarily unavailable")
	if countCalls(f, "@/r/tui show "+treeRoot) != 1 {
		t.Fatal("opening an errored preview unexpectedly repeated the read")
	}
	f.mu.Lock()
	delete(f.errors, "@/r/tui show "+treeRoot)
	f.mu.Unlock()
	var pending tasksctl.PendingResult
	if err := json.Unmarshal([]byte(goldenPendingFixture), &pending); err != nil {
		t.Fatal(err)
	}
	f.on("/r/tui", "show "+treeRoot, treeShow(treeRoot, map[string]any{"decisions": []*tasksctl.LogicalDecision{pending.Items[0].Decision}}))
	d.Key("f5")
	d.Expect("Task body for " + treeRoot)
	d.Key("i")
	if app.overlay == nil {
		t.Fatal("Task action did not open the pending decision")
	}
	d.Key("esc")
	if app.overlay != nil || !v.detail.focused {
		t.Fatal("first Escape should close the decision overlay")
	}
	d.Key("backspace")
	d.Expect("Tree [focus]")
	d.Key("/")
	d.Type("z0lh")
	d.Key("esc")
	d.Expect("/z0lh", "no rows match")
	if v.current() != nil || app.top() != v {
		t.Fatal("literal Tree commands escaped the filter editor")
	}
}

func TestTreeDetailDropsBackgroundResultAndReloadsAfterForm(t *testing.T) {
	f := treeDetailFake()
	d, v, app := treeDetailDriver(t, f, 80)
	_, show := app.update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	background := show().(loadMsg)
	_, open := app.update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	d.Run(open)
	if app.top() == v {
		t.Fatal("edit form did not cover Project")
	}
	d.Feed(background)
	if v.detail.task.data != nil {
		t.Fatal("the covered project accepted a background response")
	}
	d.Key("esc")
	d.Expect("Task [focus]", "Task body for "+treeRoot)
	if countCalls(f, "@/r/tui show "+treeRoot) != 3 {
		t.Fatalf("expected original preview, edit read and one return refresh: %v", f.calls)
	}
}

func TestTreeDetailReturnsToTheSameScrolledTreeWindow(t *testing.T) {
	f := treeDetailFake()
	var nodes []map[string]any
	for _, id := range []string{treeRoot, treeZ, treeA, treeDeep, "tui-000006", "tui-000007", "tui-000008", treeSolo} {
		nodes = append(nodes, treeBranch(id, "Task "+id))
	}
	f.on("", "tree --project tui", treeJSON(nodes...))
	d, v, _ := treeDetailDriver(t, f, 136)
	d.Feed(tea.WindowSizeMsg{Width: 136, Height: 9})
	d.Key("end")
	d.Expect("Task " + treeSolo)
	offset := v.offset
	if offset <= 0 {
		t.Fatal("the selected row did not scroll the tree")
	}
	d.Key("l")
	d.Key("j")
	d.Key("esc")
	d.Expect("Tree [focus]")
	assertTreeSelection(t, v, treeSolo)
	if v.offset != offset {
		t.Fatalf("tree scroll offset after focus = %d, want %d", v.offset, offset)
	}
}
