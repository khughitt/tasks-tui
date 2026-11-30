package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/khughitt/tasks-tui/internal/tasksctl"
	"github.com/khughitt/tasks-tui/internal/uitest"
)

const (
	treeRoot = "tui-000001"
	treeZ    = "tui-000003"
	treeA    = "tui-000002"
	treeDeep = "tui-000004"
	treeSolo = "tui-000005"
)

func treeBranch(id, title string, children ...map[string]any) map[string]any {
	desc := map[string]any{}
	raw, _ := json.Marshal(row(id, "todo", 2))
	_ = json.Unmarshal(raw, &desc)
	desc["title"] = title
	if len(children) > 0 {
		desc["children"] = children
	}
	return desc
}

func treeJSON(nodes ...map[string]any) string {
	if nodes == nil {
		nodes = []map[string]any{}
	}
	raw, _ := json.Marshal(map[string]any{"nodes": nodes, "warnings": []string{"tree diagnostic"}})
	return string(raw)
}

func treeFixture() string {
	return treeJSON(treeBranch(treeSolo, "Standalone"),
		treeBranch(treeRoot, "Project branch",
			treeBranch(treeZ, "Z branch", treeBranch(treeDeep, "Hidden grandchild")),
			treeBranch(treeA, "A branch", treeBranch("tui-000006", "Unrelated descendant"))))
}

func treeViewFor(t *testing.T, f *fakeRunner) (*uitest.Driver, *projectView, *App) {
	t.Helper()
	env := testEnv(f)
	proj := newProjectView(env, "tui")
	app := New(env, Options{Stack: []view{&stubView{name: "Projects"}, proj}})
	return uitest.New(t, app, 100, 40), proj, app
}

func assertTreeIDs(t *testing.T, v *projectView, want ...string) {
	t.Helper()
	var got []string
	for _, row := range v.rows {
		got = append(got, row.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("visible IDs = %v, want %v", got, want)
	}
}

func assertTreeSelection(t *testing.T, v *projectView, want string) {
	t.Helper()
	if got := v.current(); got == nil || got.ID != want {
		t.Fatalf("selection = %+v, want %s", got, want)
	}
}

func TestTreeNavigationFilterAndTabCycle(t *testing.T) {
	f := projectFake()
	f.on("", "tree --project tui", treeFixture())
	f.on("", "list --project tui --pending", `{"observed_at":"t","coverage":{"complete":true,"unavailable_projects":[]},"items":[],"warnings":[]}`)
	f.on("/r/tui", "show "+treeDeep, showJSON(tasksctl.Task{ID: treeDeep, Title: "Hidden grandchild", Status: "todo", Body: "Grandchild detail"}, nil))
	d, v, app := treeViewFor(t, f)
	assertTreeIDs(t, v, treeRoot, treeZ, treeA, treeSolo)
	d.Expect("0 Tree 4", "Ungrouped tasks", "├", "└")
	assertTreeSelection(t, v, treeRoot)
	d.Key("h")
	assertTreeSelection(t, v, treeRoot)
	d.Key("j")
	d.Key("z")
	assertTreeIDs(t, v, treeRoot, treeZ, treeDeep, treeA, treeSolo)
	d.Expect("0 Tree 5")
	d.Key("down")
	d.Key("z")
	assertTreeSelection(t, v, treeDeep)
	assertTreeIDs(t, v, treeRoot, treeZ, treeDeep, treeA, treeSolo)
	if f.called("@/r/tui show " + treeDeep) {
		t.Fatal("moving the tree cursor must not read detail")
	}
	d.Key("right")
	if app.top() != v {
		t.Fatal("Tree should own the narrow full-screen detail")
	}
	d.Expect("Grandchild detail")
	d.ExpectNot("0 Tree 5")
	d.Key("left")
	assertTreeSelection(t, v, treeDeep)
	d.Key("k")
	d.Key("z")
	d.Key("/")
	d.Type("grandchild")
	d.Key("esc")
	assertTreeIDs(t, v, treeRoot, treeZ, treeDeep)
	d.Expect("0 Tree 1")
	d.ExpectNot("Ungrouped tasks")
	d.Key("z")
	assertTreeIDs(t, v, treeRoot, treeZ, treeDeep)
	d.Key("j")
	assertTreeSelection(t, v, treeDeep)
	d.Key("/")
	for range len("grandchild") {
		d.Key("backspace")
	}
	d.Key("esc")
	assertTreeSelection(t, v, treeDeep)
	assertTreeIDs(t, v, treeRoot, treeZ, treeDeep, treeA, treeSolo)
	d.Key("j")
	d.Key("j")
	assertTreeSelection(t, v, treeSolo)
	for _, want := range []tab{tabReady, tabDoing, tabOpen, tabIdeas, tabDone, tabPending} {
		d.Key("tab")
		if v.tab != want {
			t.Fatalf("tab cycle selected %v, want %v", v.tab, want)
		}
	}
	d.Key("tab")
	d.Expect("0 Tree 5")
	d.Key("shift+tab")
	if v.tab != tabPending {
		t.Fatalf("reverse tab cycle = %v", v.tab)
	}
	d.Key("0")
	d.Expect("0 Tree 5")
	d.Key("1")
	d.Expect("1 Ready 2")
}

func TestTreeGuidesLeadIDsAndKeepTitlesAligned(t *testing.T) {
	f := projectFake()
	f.on("", "tree --project tui", treeFixture())
	d, _, _ := treeViewFor(t, f)
	d.Expect("▾ "+treeRoot, "├─ ▸ "+treeZ, "└─ ▸ "+treeA)
	d.Key("j")
	d.Key("z")
	d.Expect("├─ ▾ "+treeZ, "│  └─ "+treeDeep)

	offset := func(label string) int {
		t.Helper()
		for _, line := range strings.Split(d.Screen(), "\n") {
			if prefix, _, found := strings.Cut(line, label); found {
				return lipgloss.Width(prefix)
			}
		}
		t.Fatalf("missing %q in Tree", label)
		return 0
	}
	if offset("Project branch") != offset("Hidden grandchild") || offset("Project branch") != offset("Standalone") {
		t.Fatal("Tree titles shifted with row depth")
	}
	if offset("Ungrouped tasks") != offset(treeSolo) {
		t.Fatal("Ungrouped tasks heading is not aligned with the ungrouped IDs")
	}
}

func TestTreeKeepsTitlesVisibleAtNarrowWidths(t *testing.T) {
	f := projectFake()
	f.on("", "tree --project tui", treeJSON(
		treeBranch(treeRoot, "Root", treeBranch(treeZ, "Fork", treeBranch(treeDeep, "Leaf"))),
		treeBranch(treeSolo, "Solo"),
	))
	d, _, _ := treeViewFor(t, f)
	d.Feed(tea.WindowSizeMsg{Width: 39, Height: 20})
	d.Expect("Root", "Fork", "Solo")
}

func TestTreeRowsUseCLIStyleRoles(t *testing.T) {
	f := projectFake()
	shelved := treeBranch(treeZ, "Shelved child")
	shelved["status"] = "shelved"
	f.on("", "tree --project tui", treeJSON(treeBranch(treeRoot, "Goal", shelved)))
	_, v, _ := treeViewFor(t, f)
	styles := coloredStyles()
	var p tasksctl.Project
	if err := json.Unmarshal([]byte(`{"prefix":"tui","root":"/r/tui","reachable":true,"counts":null,"total":null,"last_activity":null,"color":"#2f63e1","id_color":"#6b95ee"}`), &p); err != nil {
		t.Fatal(err)
	}
	styles.projects["tui"] = p
	rt := styles.layoutRows(v.rows, 100, time.Now())
	rt.addTreeGuides()
	goalID := rt.cells[0][1].spans[1].style.Render(treeRoot)
	if !strings.Contains(goalID, "38;2;107;149;238") || !sgr(goalID, "1") {
		t.Errorf("goal ID needs its supplied shade and bold weight: %q", goalID)
	}
	child := rt.cells[1]
	if title := child[9].spans[0].style.Render("Shelved child"); !strings.Contains(title, "38;2;") || sgr(title, "2") || sgr(title, "3") {
		t.Errorf("shelved title needs project color with ordinary emphasis: %q", title)
	}
	if status := child[6].spans[0].style.Render("shelved"); !sgr(status, "2") || sgr(status, "3") {
		t.Errorf("shelved status needs dim emphasis: %q", status)
	}
	if tags := child[9].tail[0].style.Render("[t]"); !sgr(tags, "2") {
		t.Errorf("tags need dim emphasis: %q", tags)
	}
	if guide := child[1].spans[0].style.Render("└─ "); !strings.Contains(guide, "38;2;") {
		t.Errorf("tree guide needs a readable color: %q", guide)
	}
}

func TestTreeReloadRecoversSelection(t *testing.T) {
	f := projectFake()
	f.on("", "tree --project tui", treeFixture())
	d, v, _ := treeViewFor(t, f)
	d.Key("j")
	d.Key("z")
	d.Key("j")
	assertTreeSelection(t, v, treeDeep)
	f.on("", "tree --project tui", treeJSON(treeBranch(treeRoot, "Parent",
		treeBranch(treeZ, "First"), treeBranch(treeA, "New parent", treeBranch(treeDeep, "Moved")))))
	d.Key("f5")
	assertTreeSelection(t, v, treeDeep)
	f.on("", "tree --project tui", treeJSON(treeBranch(treeRoot, "Parent",
		treeBranch(treeZ, "First"), treeBranch(treeA, "Surviving ancestor")), treeBranch(treeSolo, "Ungrouped")))
	d.Key("f5")
	assertTreeSelection(t, v, treeA)
	d.Key("j")
	assertTreeSelection(t, v, treeSolo)
	f.on("", "tree --project tui", treeJSON(treeBranch(treeRoot, "Parent", treeBranch(treeZ, "First"))))
	d.Key("f5")
	assertTreeSelection(t, v, treeZ)
	f.on("", "tree --project tui", treeJSON())
	d.Key("f5")
	d.Expect("no tasks in the tree")
	if v.current() != nil {
		t.Fatal("an empty tree must have no action target")
	}
}

func TestTreePrimeMarkersDriveActions(t *testing.T) {
	f := projectFake()
	parked := parkedRow(treeDeep, "Parked", "todo", "/wt/c")
	stale := &tasksctl.ClaimInfo{Owner: "stale owner", Worktree: "/wt/s", Host: "other"}
	live := &tasksctl.ClaimInfo{Owner: "live owner", Live: true, Worktree: "/wt/live", Host: "h"}
	parked.Claim = stale
	doing := row(treeRoot, "doing", 2)
	doing.Claim = live
	doingDuplicate := row(treeDeep, "doing", 2)
	doingDuplicate.Claim = live
	ready := row(treeDeep, "todo", 2)
	ready.Park = &tasksctl.ParkInfo{Worktree: "/wt/other"}
	standalone := row(treeSolo, "todo", 2)
	standalone.Claim = stale
	prime := tasksctl.PrimeResult{Prefix: "tui", Ready: []tasksctl.Row{ready, standalone, row("tui-000099", "todo", 2)}, Doing: []tasksctl.Row{doing, doingDuplicate}, Parked: []tasksctl.ParkedRow{parked}, Warnings: []string{"stale claim warning"}}
	raw, _ := json.Marshal(prime)
	f.on("", "prime --project tui", string(raw))
	f.on("", "tree --project tui", treeFixture())
	f.on("/wt/c", "start "+treeDeep, `{"id":"`+treeDeep+`","warnings":[]}`)
	f.on("/wt/live", "start "+treeRoot, `{"id":"`+treeRoot+`","warnings":[]}`)
	f.on("/r/tui", "start "+treeSolo, `{"id":"`+treeSolo+`","warnings":[]}`)
	f.on("/r/tui", "start "+treeDeep, `{"id":"`+treeDeep+`","warnings":[]}`)
	d, v, _ := treeViewFor(t, f)
	d.Expect("◆", "live owner")
	assertTreeIDs(t, v, treeRoot, treeZ, treeA, treeSolo)
	d.Key("space")
	if countCalls(f, "@/wt/live start "+treeRoot) != 1 || countCalls(f, "tree --project tui") != 2 || countCalls(f, "prime --project tui") != 2 {
		t.Fatalf("live claim start or reload calls: %v", f.calls)
	}
	d.Key("end")
	assertTreeSelection(t, v, treeSolo)
	d.Key("space")
	d.Key("home")
	d.Key("j")
	d.Key("z")
	d.Key("j")
	d.Expect("◇", "⏸", "stale owner")
	assertTreeSelection(t, v, treeDeep)
	if target := v.current(); target.Park.Worktree != "/wt/c" || target.Claim.Live {
		t.Fatalf("marker precedence = %+v", target)
	}
	if !slices.Equal(v.warnings(), []string{"prime --project tui: stale claim warning", "tree --project tui: tree diagnostic"}) {
		t.Fatalf("warnings = %v", v.warnings())
	}
	f.on("", "prime --project tui", primeJSON("tui"))
	d.Key("space")
	assertTreeSelection(t, v, treeDeep)
	if target := v.current(); target.Park != nil || target.Claim != nil {
		t.Fatalf("cleared marker remains in target: %+v", target)
	}
	d.Key("space")
	wantWrites := []string{"@/wt/live start " + treeRoot, "@/r/tui start " + treeSolo, "@/wt/c start " + treeDeep, "@/r/tui start " + treeDeep}
	if got := f.writes(); !slices.Equal(got, wantWrites) {
		t.Fatalf("action calls = %v, want %v", got, wantWrites)
	}
	if countCalls(f, "tree --project tui") != 5 || countCalls(f, "prime --project tui") != 5 {
		t.Fatalf("reload calls: %v", f.calls)
	}
	for _, call := range f.calls {
		if strings.Contains(call, "show ") || strings.Contains(call, "--parked") {
			t.Fatalf("unexpected supplementary lookup %q", call)
		}
	}
}

func TestTreeDeepGuidesLeaveRoomForWideTitle(t *testing.T) {
	f := projectFake()
	node := treeBranch(treeDeep, "界界 Task")
	for _, id := range []string{"tui-000013", "tui-000012", "tui-000011", treeRoot} {
		node = treeBranch(id, "Nested parent", node)
	}
	f.on("", "tree --project tui", treeJSON(node))
	d, _, _ := treeViewFor(t, f)
	d.Feed(tea.WindowSizeMsg{Width: 49, Height: 20})
	for range 3 {
		d.Key("j")
		d.Key("z")
	}
	d.Key("j")
	d.Expect("界界 Task")
}

func TestTreeRefreshFailureAndTabChangeKeepTargetsConsistent(t *testing.T) {
	f := projectFake()
	f.on("", "tree --project tui", treeFixture())
	d, v, _ := treeViewFor(t, f)
	d.Key("j")
	f.on("", "tree --project tui", &tasksctl.Error{Kind: "io", Detail: "forest unavailable"})
	d.Key("f5")
	d.Expect("forest unavailable")
	assertTreeSelection(t, v, treeZ)
	f.mu.Lock()
	delete(f.errors, "tree --project tui")
	f.mu.Unlock()
	pending := v.reload()
	_, next := v.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if next != nil || v.current() != nil {
		t.Fatalf("switching tabs while loading left an action target: %+v", v.current())
	}
	d.Run(pending)
	d.Expect("1 Ready 2")
	assertTreeSelection(t, v, "tui-aaa111")
	d.ExpectNot(treeZ)
}

func TestTreeShortensGuidesBeforeClippingTitleForTags(t *testing.T) {
	f := projectFake()
	const title = "界界 A long task title"
	node := treeBranch(treeDeep, title)
	node["tags"] = []string{"a-tag-that-is-long-enough-to-compete-with-the-title"}
	for _, id := range []string{"tui-000013", "tui-000012", "tui-000011", treeRoot} {
		node = treeBranch(id, "Nested parent", node)
	}
	f.on("", "tree --project tui", treeJSON(node))
	d, _, _ := treeViewFor(t, f)
	d.Feed(tea.WindowSizeMsg{Width: 79, Height: 20})
	for range 3 {
		d.Key("j")
		d.Key("z")
	}
	d.Key("j")
	d.Expect(title)
}
