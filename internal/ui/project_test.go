package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/khughitt/tasks-tui/internal/tasksctl"
)

func projectFake() *fakeRunner {
	f := newFake()
	f.on("", "tags --project tui", `{"tags":[],"warnings":[]}`)
	f.on("", "tags --project ops", `{"tags":[],"warnings":[]}`)
	f.on("/r/tui", "show tui-ddd444", showJSON(tasksctl.Task{ID: "tui-ddd444", Title: "Title of tui-ddd444", Status: "todo", Priority: 3, Created: "2026-09-13T09:00:00Z", Updated: "2026-09-13T10:00:00Z", Depends: []string{}, Tags: []string{}, Body: "unique task body", Notes: []tasksctl.Note{}}, nil))
	f.on("", "prime --project tui", primeJSON("tui"))
	rows := rowsJSON(row("tui-aaa111", "todo", 2), row("tui-ddd444", "todo", 3))
	f.on("", "ready --project tui", rows)
	f.on("", "tree --project tui", strings.Replace(rows, `"tasks"`, `"nodes"`, 1))
	f.on("/r/tui", "show tui-aaa111", showJSON(tasksctl.Task{ID: "tui-aaa111", Title: "Preview", Status: "todo", Priority: 2, Created: "t", Updated: "t"}, nil))
	f.on("", "list --project tui --status doing", rowsJSON(row("tui-bbb222", "doing", 1)))
	f.on("", "list --project tui --parked", parkedJSON(parkedRow("tui-ccc333", "parked one", "todo", "/wt/c")))
	f.on("", "list --project tui", rowsJSON(row("tui-aaa111", "todo", 2), row("tui-bbb222", "doing", 1)))
	f.on("", "list --project tui --status idea", rowsJSON(row("tui-eee555", "idea", 2)))
	f.on("", "list --project tui --status done --sort updated", rowsJSON(row("tui-fff666", "done", 2)))
	return f
}

func newReadyProjectView(env *Env, prefix string) *projectView {
	v := newProjectView(env, prefix)
	v.tab = tabReady
	return v
}

func TestProjectViewTabsFilterAndCurrent(t *testing.T) {
	f := projectFake()
	env := testEnv(f)
	pv := newReadyProjectView(env, "tui")
	d := drive(t, New(env, Options{Stack: []view{pv}}))
	d.Expect("tui-aaa111", "tui-ddd444", "tui", "/r/tui", "1 doing", "2 todo", "1 idea", "0 blocked")
	if cur := pv.current(); cur == nil || cur.ID != "tui-aaa111" {
		t.Fatalf("current %+v", cur)
	}
	d.Key("j")
	if cur := pv.current(); cur == nil || cur.ID != "tui-ddd444" {
		t.Fatalf("after j current %+v", cur)
	}
	d.Key("tab")
	d.Expect("tui-bbb222", "tui-ccc333", "⏸", "user")
	d.Key("j")
	if cur := pv.current(); cur == nil || cur.ID != "tui-ccc333" || cur.Park == nil {
		t.Fatalf("parked row target %+v", cur)
	}
	d.Key("4")
	d.Expect("tui-eee555")
	d.Key("5")
	d.Expect("tui-fff666")
	d.Key("shift+tab")
	d.Expect("tui-eee555")
	d.Key("1")
	d.Expect("tui-ddd444")
	d.Key("/")
	d.Type("ddd")
	d.Key("enter")
	d.ExpectNot("tui-aaa111")
	if cur := pv.current(); cur == nil || cur.ID != "tui-ddd444" || len(pv.rows) != 1 {
		t.Fatalf("filter: rows=%d current=%+v", len(pv.rows), cur)
	}
	d.Key("i")
	d.Expect("unique task body")
	d.Key("esc")
	d.Key("enter")
	d.Expect("unique task body")
	if !f.called("ready --project tui") || !f.called("prime --project tui") {
		t.Fatal("ready and prime must have loaded")
	}
}

func TestProjectViewUnresolvedHasNoTarget(t *testing.T) {
	f := projectFake()
	f.on("", "list --project tui --parked", parkedJSON(tasksctl.ParkedRow{ID: "tui-ggg777", Title: "gone", Tags: []string{}, Park: &tasksctl.ParkInfo{At: "t", WaitingOn: "agent", NextStep: "n", Session: "s", Owner: "o", Host: "h", Worktree: "/wt/g"}}))
	f.on("", "list --project tui --status doing", rowsJSON())
	env := testEnv(f)
	pv := newProjectView(env, "tui")
	d := drive(t, New(env, Options{Stack: []view{pv}}))
	d.Key("2")
	d.Expect("unresolved", "⏸", "agent")
	if pv.current() != nil {
		t.Fatal("an unresolved parked row offers no transitions")
	}
}

func TestProjectViewMergesParkedDoingRows(t *testing.T) {
	f := projectFake()
	f.on("", "list --project tui --parked", parkedJSON(parkedRow("tui-bbb222", "Title of tui-bbb222", "doing", "/wt/b"), parkedRow("tui-ccc333", "parked one", "todo", "/wt/c")))
	env := testEnv(f)
	pv := newProjectView(env, "tui")
	d := drive(t, New(env, Options{Stack: []view{pv}}))
	d.Key("2")
	if len(pv.rows) != 2 || pv.current() == nil || pv.current().Park == nil || strings.Count(d.Screen(), "Title of tui-bbb222") != 1 {
		t.Fatalf("parked doing merge rows=%d current=%+v", len(pv.rows), pv.current())
	}
}

func TestProjectViewFilterUTF8AndSelectionPosition(t *testing.T) {
	f := projectFake()
	env := testEnv(f)
	pv := newReadyProjectView(env, "tui")
	d := drive(t, New(env, Options{Stack: []view{pv}}))
	d.Key("/")
	d.Type("sé")
	d.Key("backspace")
	if pv.filter != "s" {
		t.Fatalf("UTF-8 backspace left %q", pv.filter)
	}
	d.Key("esc")
	d.Key("esc")
	if d.Quit || len(f.writes()) != 0 {
		t.Fatalf("filter keys escaped to app: quit=%v writes=%v", d.Quit, f.writes())
	}
	pv.filter = ""
	pv.all = []rowView{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	pv.rows = append([]rowView(nil), pv.all...)
	pv.sel = 2
	pv.all = pv.all[:1]
	pv.applyFilter()
	if pv.sel != 0 {
		t.Fatalf("selection = %d, want clamped previous position", pv.sel)
	}
}

func TestProjectCycleSort(t *testing.T) {
	pv := newReadyProjectView(testEnv(newFake()), "tui")
	pv.all = []rowView{
		{ID: "c", Priority: intp(3), Size: "l", Complexity: "high", Title: "Zulu", Updated: "2026-09-13T12:00:00Z"},
		{ID: "a", Priority: intp(1), Size: "xs", Complexity: "low", Title: "alpha", Updated: "bad"},
		{ID: "b", Priority: intp(2), Size: "m", Complexity: "mid", Title: "Bravo", Updated: "2026-09-13T10:00:00Z"},
	}
	pv.rows = append([]rowView(nil), pv.all...)
	pv.sel = 1
	pv.cycleSort("prio")
	if got := []string{pv.rows[0].ID, pv.rows[1].ID, pv.rows[2].ID}; !slices.Equal(got, []string{"a", "b", "c"}) || pv.current().ID != "a" {
		t.Fatalf("ascending priority = %v, selected=%v", got, pv.current())
	}
	pv.cycleSort("prio")
	if got := []string{pv.rows[0].ID, pv.rows[1].ID, pv.rows[2].ID}; !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Fatalf("descending priority = %v", got)
	}
	pv.cycleSort("prio")
	if got := []string{pv.rows[0].ID, pv.rows[1].ID, pv.rows[2].ID}; !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Fatalf("cleared sort = %v", got)
	}
}

func TestProjectCycleSortKeepsMissingRowsLast(t *testing.T) {
	pv := newReadyProjectView(testEnv(newFake()), "tui")
	pv.all = []rowView{{ID: "z"}, {ID: "a"}, {ID: "b", Priority: intp(1)}, {ID: "c", Status: "todo", Unresolved: true}, {ID: "d", Status: "idea"}}
	pv.cycleSort("prio")
	if got := []string{pv.rows[0].ID, pv.rows[1].ID, pv.rows[2].ID, pv.rows[3].ID, pv.rows[4].ID}; !slices.Equal(got, []string{"b", "a", "c", "d", "z"}) {
		t.Fatalf("priority missing rows = %v", got)
	}
	pv.all = []rowView{{ID: "c", Status: "todo", Unresolved: true}, {ID: "d", Status: "idea"}}
	pv.cycleSort("status")
	if got := pv.rows[len(pv.rows)-1].ID; got != "c" {
		t.Fatalf("unresolved status sorts last, got %q", got)
	}
}

func TestProjectSortChordsRetainHeadersAndOrderAge(t *testing.T) {
	pv := newReadyProjectView(testEnv(newFake()), "tui")
	pv.all = []rowView{{ID: "old", Updated: "2026-09-01T00:00:00Z"}, {ID: "new", Updated: "2026-09-15T00:00:00Z"}}
	pv.applyFilter()
	pv.update(tea.KeyPressMsg{Text: "s a"})
	if pv.rows[0].ID != "new" || pv.headerLabels()["age"] != "age↑" || pv.capturing() {
		t.Fatalf("ascending age sorts youngest first and shows header: rows=%v labels=%v", pv.rows, pv.headerLabels())
	}
	pv.update(tea.KeyPressMsg{Text: "S a"})
	if pv.rows[0].ID != "old" || pv.headerLabels()["age"] != "age↓" {
		t.Fatalf("descending age sorts oldest first and shows header: rows=%v labels=%v", pv.rows, pv.headerLabels())
	}
}

func intp(n int) *int { return &n }

func TestProjectViewWarningSourcesAndBackgroundDrain(t *testing.T) {
	f := projectFake()
	f.on("", "prime --project tui", strings.Replace(primeJSON("tui"), "tui has a stale claim file", "prime warning", 1))
	f.on("", "list --project tui --status doing", `{"tasks":[],"warnings":["doing warning"]}`)
	f.on("", "list --project tui --parked", `{"tasks":[],"warnings":["parked warning"]}`)
	env := testEnv(f)
	pv := newProjectView(env, "tui")
	app := New(env, Options{Stack: []view{pv}})
	d := drive(t, app)
	d.Key("2")
	want := []string{"prime --project tui: prime warning", "list --project tui --status doing: doing warning", "list --project tui --parked: parked warning"}
	if got := pv.warnings(); !slices.Equal(got, want) {
		t.Fatalf("load warnings are the view's, in load order: %q", got)
	}
	if len(app.Messages()) != 0 {
		t.Fatalf("load warnings stay out of the log: %+v", app.Messages())
	}
	d.Expect("⚠ 3")
	f.on("", "list --project tui --status doing", `{"tasks":[],"warnings":[]}`)
	f.on("", "list --project tui --parked", `{"tasks":[],"warnings":[]}`)
	d.Key("f5")
	if got := pv.warnings(); !slices.Equal(got, want[:1]) {
		t.Fatalf("a reload replaces the warnings: %q", got)
	}
	d.Expect("⚠ 1")
	pending := func(gen uint64) tea.Cmd { return func() tea.Msg { return gen } }
	before := len(pv.rows)
	pv.loader.Request(pending)
	gen := pv.loader.gen
	pv.loader.Request(pending)
	_, cmd := pv.update(loadMsg{loader: pv.loader.ID(), gen: gen, data: projectData{tab: pv.tab, rows: []rowView{{ID: "leak"}}}, err: errors.New("leak"), background: true})
	if cmd == nil || cmd() != uint64(gen+1) || len(pv.rows) != before || (len(pv.rows) > 0 && pv.rows[0].ID == "leak") {
		t.Fatal("background result must drain pending work without storing data or notices")
	}
}

func TestProjectViewHiddenResultIsDroppedThenPopReloads(t *testing.T) {
	f := projectFake()
	env := testEnv(f)
	pv := newProjectView(env, "tui")
	pv.rows = []rowView{{ID: "kept"}}
	app := New(env, Options{Stack: []view{pv}})
	if pv.reload() == nil {
		t.Fatal("initial parent load must start")
	}
	gen := pv.loader.gen
	app.push(&stubView{name: "child"})
	app.Update(loadMsg{loader: pv.loader.ID(), gen: gen, data: projectData{tab: tabReady, rows: []rowView{{ID: "leak"}}}, err: errors.New("hidden failure")})
	if pv.rows[0].ID != "kept" || len(app.Messages()) != 0 {
		t.Fatalf("hidden parent result leaked: rows=%+v messages=%+v", pv.rows, app.Messages())
	}
	cmd := app.pop()
	if cmd == nil {
		t.Fatal("returning to the parent must start a reload after its hidden completion")
	}
	msg := cmd()
	if _, ok := msg.(loadMsg); !ok {
		t.Fatalf("reload returned %T, want loadMsg", msg)
	}
}

func TestProjectViewPillTabCountHeaderRowAndEmptyStates(t *testing.T) {
	f := projectFake()
	f.on("", "list --project tui --status idea", rowsJSON())
	env := testEnv(f)
	pv := newReadyProjectView(env, "tui")
	app := New(env, Options{Stack: []view{pv}})
	d := drive(t, app)
	d.Expect(" 1 Ready 2 ", "status", "title", "  2 Doing")
	if pill := env.Styles.ActiveLabel("tui", " 1 Ready 2 "); !strings.Contains(app.render(), pill) {
		t.Fatalf("active tab is a pill: %q", app.render())
	}
	d.ExpectNot("2 rows")
	d.Key("/")
	d.Type("ddd")
	d.Expect("/ddd · 1 of 2", " 1 Ready 1 ")
	d.Key("esc")
	d.Key("/")
	for range 3 {
		d.Key("backspace")
	}
	d.Key("esc")
	d.Expect(" 1 Ready 2 ")
	d.Key("4")
	d.Expect("no ideas — a then ? files one", " 4 Ideas 0 ")
	d.Key("/")
	d.Type("zzz")
	d.Expect("no rows match /zzz")
	d.Key("esc")
	d.Key("/")
	for range 3 {
		d.Key("backspace")
	}
	d.Key("esc")
	d.Key("2")
	d.Expect(" 2 Doing 2 ")
	cmd := pv.setTab(tabReady)
	if !strings.Contains(d.Screen(), " 1 Ready 2 ") || !strings.Contains(d.Screen(), " 2 Doing ") {
		t.Fatalf("pending tab keeps its last count:\n%s", app.render())
	}
	d.Run(cmd)
	d.Expect(" 1 Ready 2 ")
}

func TestProjectViewSortChordsHLTabsAndGGTop(t *testing.T) {
	f := projectFake()
	env := testEnv(f)
	pv := newReadyProjectView(env, "tui")
	app := New(env, Options{Stack: []view{pv}})
	d := drive(t, app)
	chord(t, d, app, "S", "p") // ready: aaa111 P2, ddd444 P3
	if pv.rows[0].ID != "tui-ddd444" {
		t.Fatalf("S p sorts priority desc: %s first", pv.rows[0].ID)
	}
	chord(t, d, app, "s", "t")
	if pv.rows[0].ID != "tui-aaa111" {
		t.Fatalf("s t sorts title asc: %s first", pv.rows[0].ID)
	}
	d.Key("l")
	d.Expect("tui-bbb222", "tui-ccc333")
	d.Key("right")
	d.Expect("tui-aaa111", "tui-bbb222")
	chord(t, d, app, "s", "p")
	if pv.rows[0].ID != "tui-bbb222" {
		t.Fatalf("the sort survives a tab switch and applies to fresh rows: %s first", pv.rows[0].ID)
	}
	d.Key("h")
	d.Key("left")
	d.Expect("tui-ddd444")
	d.Key("j")
	chord(t, d, app, "g", "g")
	if pv.sel != 0 {
		t.Fatal("g g jumps to the top")
	}
	d.Key("end")
	if pv.sel != 1 {
		t.Fatal("end jumps to the bottom")
	}
	d.Key("home")
	d.Key("3")
	d.Expect("tui-aaa111", "tui-bbb222")
	if pv.sel != 0 || pv.tab != tabOpen {
		t.Fatalf("3 selects tab 3: tab=%d sel=%d", pv.tab, pv.sel)
	}
}

func TestOpenShowsShelfAndStartRefusalPreservesReviewRoute(t *testing.T) {
	f := projectFake()
	f.on("", "list --project tui", rowsJSON(row("tui-abc999", "shelved", 2)))
	f.on("/r/tui", "start tui-abc999", &tasksctl.Error{Kind: "invalid_transition", Detail: "shelved work must return to review: tasks unshelve tui-abc999"})
	env := testEnv(f)
	app := New(env, Options{Stack: []view{newProjectView(env, "tui")}})
	d := drive(t, app)
	d.Expect("tui-aaa111", "tui-ddd444")
	d.ExpectNot("tui-abc999")
	d.Key("3")
	d.Expect("tui-abc999", "shelved")
	d.Key("space")
	d.Expect("tasks unshelve tui-abc999")
	d.ExpectNot("[F]")
	if !logged(app, LevelError, "start tui-abc999: invalid_transition: shelved work must return to review: tasks unshelve tui-abc999") {
		t.Fatalf("refusal missing: %+v", app.Messages())
	}
	if countCalls(f, "@/r/tui start --force tui-abc999") != 0 || len(f.writes()) != 1 {
		t.Fatalf("unexpected writes: %v", f.writes())
	}
	d.Key("4")
	d.Expect("tui-eee555")
	d.ExpectNot("tui-abc999")
}

func TestProjectViewTabSwitchShowsLoadingNotPreviousRows(t *testing.T) {
	env := testEnv(projectFake())
	pv := newReadyProjectView(env, "tui")
	d := drive(t, New(env, Options{Stack: []view{pv}}))
	d.Expect("tui-aaa111")
	_, load := pv.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if load == nil {
		t.Fatal("a tab switch loads the new tab")
	}
	screen := ansi.Strip(pv.render(120, 20))
	if strings.Contains(screen, "tui-aaa111") || !strings.Contains(screen, "loading Doing …") {
		t.Fatalf("the previous tab's rows stay until the new tab loads:\n%s", screen)
	}
	if pv.current() != nil {
		t.Fatalf("row actions target the previous tab while the new one loads: %+v", pv.current())
	}
	d.Run(load)
	d.Expect("tui-bbb222")
	d.ExpectNot("loading")
	d.Key("1")
	d.Expect("tui-aaa111")
}
