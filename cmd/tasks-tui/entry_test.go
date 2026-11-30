package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/khughitt/tasks-tui/internal/tasksctl"
	"github.com/khughitt/tasks-tui/internal/ui"
	"github.com/khughitt/tasks-tui/internal/uitest"
)

type replyRunner struct {
	replies map[string]string
	calls   []string
}

func (r *replyRunner) Run(_ context.Context, dir string, args ...string) ([]byte, error) {
	k := strings.Join(args, " ")
	if dir != "" {
		k = "@" + dir + " " + k
	}
	r.calls = append(r.calls, k)
	if rep, ok := r.replies[k]; ok {
		return []byte(rep), nil
	}
	return nil, &tasksctl.Error{Kind: "task_not_found", Detail: k}
}

func env(r *replyRunner) *ui.Env {
	return &ui.Env{Client: &tasksctl.Client{R: r}, Roots: map[string]string{"tui": "/r/tui"}, Styles: ui.NewStyles(),
		Exists: func(p string) bool { return p == "/wt/x" || p == "/r/tui" }}
}

func TestResolveStartByIdPrefersParkedFeed(t *testing.T) {
	parked, _ := json.Marshal(map[string]any{"tasks": []tasksctl.ParkedRow{{ID: "tui-abc123", Title: "T", Tags: []string{}, Park: &tasksctl.ParkInfo{At: "t", Worktree: "/wt/x", WaitingOn: "user", NextStep: "n", Session: "s", Owner: "o", Host: "h"}}}, "warnings": []string{"store pruned"}})
	r := &replyRunner{replies: map[string]string{"list --project tui --parked": string(parked)}}
	stack, err := resolveStart(context.Background(), env(r), "tui-abc123", false, "/elsewhere")
	if err != nil || len(stack) != 3 {
		t.Fatalf("stack=%d err=%v", len(stack), err)
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "@/r/tui show") {
			t.Fatal("a parked task must not be looked up with show at the root first")
		}
	}
}

func TestResolveStartByIDKeepsUnresolvedParkReadOnly(t *testing.T) {
	const parked = `{"tasks":[{"id":"tui-abc123","title":"Parked task","park":{"at":"t","worktree":"/wt/x","waiting_on":"user","next_step":"Resume here","session":"s","owner":"o","host":"h"}}],"warnings":[]}`
	const show = `{
		"task":{"id":"tui-abc123","title":"Parked task","status":"todo","priority":2,"parallel":false,"created":"t","updated":"t","body":"Branch details"},
		"actions":[{"action":"pick_up","actor":"agent","available":true,"reasons":[],"signals":[]}],
		"decisions":[{
			"id":"6f76bdab-e417-4ae7-81ce-09fc70d6487a","type":"decision","at":"t","by":"user",
			"subject":{},"data":{"kind":"question","origin":"scope","text":"Check scope","source":"direct"},
			"state":"open","resolution":null,"seen_scope":null,"scope_changed_since_open":null,
			"open_dependents":{"tasks":[],"complete":true,"unavailable_projects":[],"observed_at":"t"}
		}],
		"warnings":[]
	}`
	const lookup = "list --project tui --parked"
	const detail = "@/wt/x show tui-abc123"
	for _, tc := range []struct {
		name string
		show bool
	}{
		{"worktree resolves", true},
		{"worktree cannot resolve", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &replyRunner{replies: map[string]string{lookup: parked}}
			if tc.show {
				r.replies[detail] = show
			}
			e := env(r)
			stack, err := resolveStart(context.Background(), e, "tui-abc123", false, "/x")
			if err != nil {
				t.Fatal(err)
			}
			d := uitest.New(t, ui.New(e, ui.Options{Stack: stack}), 120, 30)
			for _, key := range []string{"space", "p", "d", "x", "e", "c", "c", "enter"} {
				d.Key(key)
			}
			if want := []string{lookup, detail}; !slices.Equal(r.calls, want) {
				t.Fatalf("unresolved task should only need reads, got %v", r.calls)
			}
			d.Expect("Parked task", "unresolved")
			if tc.show {
				d.Expect("Branch details", "Check scope")
				d.ExpectNot("pick_up")
				d.ExpectNot("enter: answer or withdraw")
				d.ExpectNot("select decision")
			}
			d.Key("W")
			d.Expect("no task highlighted")
		})
	}
}

func TestResolveStartByIdFallsBackToRootShow(t *testing.T) {
	empty := `{"tasks":[],"warnings":[]}`
	show := `{"task":{"id":"tui-abc123","title":"T","status":"todo","priority":2,"size":null,"complexity":null,"process":null,"parallel":false,"every":null,"owner":null,"created":"2026-09-13T00:00:00Z","updated":"2026-09-13T00:00:00Z","started":null,"completed":null,"last_done":null,"depends":[],"parent":null,"tags":[],"source":null,"model":null,"agent":null,"spec":null,"plan":null,"step":null,"body":"","notes":[]},"spec_path":null,"plan_path":null,"step_found":null,"depends_on":[],"parent":null,"children":[],"claim":null,"park":null,"escalation":null,"periodic":null,"warnings":[]}`
	r := &replyRunner{replies: map[string]string{"list --project tui --parked": empty, "@/r/tui show tui-abc123": show}}
	if _, err := resolveStart(context.Background(), env(r), "tui-abc123", false, "/x"); err != nil {
		t.Fatal(err)
	}
	r = &replyRunner{replies: map[string]string{"list --project tui --parked": empty}}
	if _, err := resolveStart(context.Background(), env(r), "tui-abc123", false, "/x"); err == nil {
		t.Fatal("an id nobody can find is an error")
	}
	if _, err := resolveStart(context.Background(), env(r), "zz-abc123", false, "/x"); err == nil {
		t.Fatal("an unregistered prefix is an error")
	}
}

func TestResolveStartPrefixCwdAndAll(t *testing.T) {
	r := &replyRunner{replies: map[string]string{}}
	if s, _ := resolveStart(context.Background(), env(r), "tui", false, "/x"); len(s) != 2 {
		t.Fatalf("prefix arg: %d views", len(s))
	}
	if s, _ := resolveStart(context.Background(), env(r), "", false, "/r/tui/sub/dir"); len(s) != 2 {
		t.Fatalf("cwd inside a root: %d views", len(s))
	}
	if s, _ := resolveStart(context.Background(), env(r), "", true, "/r/tui"); len(s) != 1 {
		t.Fatalf("--all: %d views", len(s))
	}
	if s, _ := resolveStart(context.Background(), env(r), "", false, "/x"); len(s) != 1 {
		t.Fatalf("outside every root: %d views", len(s))
	}
}

func TestResolveStartByIDReturnsToTree(t *testing.T) {
	const root, child, entered = "tui-100001", "tui-100002", "tui-100003"
	show := func(id string) string {
		return `{"task":{"id":"` + id + `","title":"Title","status":"todo","priority":2,"parallel":false,"created":"t","updated":"t","body":"Details for ` + id + `"},"warnings":[]}`
	}
	node := func(id, children string) string {
		return `{"id":"` + id + `","title":"Title","status":"todo","priority":2,"updated":"t","child_count":0,"open_descendant_count":0` + children + `}`
	}
	for _, tc := range []struct{ name, nodes, selected string }{
		{"nested", node(root, `,"children":[`+node(child, `,"children":[`+node(entered, "")+`]`)+`]`), entered},
		{"absent", node(root, ""), root},
		{"empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &replyRunner{replies: map[string]string{
				"list --project tui --parked": `{"tasks":[],"warnings":[]}`,
				"@/r/tui show " + entered:     show(entered),
				"@/r/tui show " + root:        show(root),
				"prime --project tui":         `{"prefix":"tui","counts":{"idea":0,"todo":0,"doing":0,"blocked":0,"shelved":0,"done":0,"dropped":0},"ready":[],"doing":[],"parked":[],"warnings":[]}`,
				"tree --project tui":          `{"nodes":[` + tc.nodes + `],"warnings":[]}`,
			}}
			e := env(r)
			stack, err := resolveStart(context.Background(), e, entered, false, "/x")
			if err != nil {
				t.Fatal(err)
			}
			d := uitest.New(t, ui.New(e, ui.Options{Stack: stack}), 120, 30)
			d.Expect("Details for " + entered)
			d.Key("esc")
			d.Expect("0 Tree")
			if tc.selected == "" {
				d.Expect("no tasks in the tree")
				return
			}
			d.Key("enter")
			d.Expect("Details for " + tc.selected)
		})
	}
}
