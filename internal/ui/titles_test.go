package ui

import "testing"

func TestFilterMatchesLongTitleAndTldr(t *testing.T) {
	f := projectFake()
	byLong, byTldr := row("tui-aaa111", "todo", 2), row("tui-ddd444", "todo", 3)
	byLong.LongTitle = "Make goals stand out"
	byTldr.Tldr = "Headings that stand out"
	f.on("", "ready --project tui", rowsJSON(byLong, byTldr, row("tui-hhh888", "todo", 2)))
	f.on("", "list --project tui --pending", `{
		"observed_at":"2026-11-24T17:07:06Z",
		"coverage":{"complete":true,"unavailable_projects":[]},
		"items":[
			{"type":"legacy_wait","task":{"id":"tui-ccc333","title":"Short","long_title":"A pending stand out sentence","status":"todo","project":"tui"},"opened_at":null,"age_seconds":null,"source":"awaiting_user","host":null,"reason":null,"text":"waiting"},
			{"type":"legacy_wait","task":{"id":"tui-iii999","title":"Other","status":"todo","project":"tui"},"opened_at":null,"age_seconds":null,"source":"awaiting_user","host":null,"reason":null,"text":"waiting"}
		],
		"warnings":[]
	}`)
	env := testEnv(f)
	pv := newReadyProjectView(env, "tui")
	d := drive(t, New(env, Options{Stack: []view{pv}}))
	d.Expect("tui-hhh888")
	d.Key("/")
	d.Type("stand out")
	d.Key("enter")
	if len(pv.rows) != 2 {
		t.Fatalf("ready filter rows=%d %+v", len(pv.rows), pv.rows)
	}
	d.Key("shift+tab")
	d.Key("shift+tab")
	d.Expect("tui-ccc333")
	if len(pv.pending) != 1 || pv.pending[0].Task.ID != "tui-ccc333" {
		t.Fatalf("pending filter %+v", pv.pending)
	}
}
