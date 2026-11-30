package ui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const treeDetailMinimum = 48

type treePreviewMsg struct{ task *taskView }

type treeDetail struct {
	task    *taskView
	pending *treePreviewMsg
	err     error
	focused bool
	stale   bool
}

func (d *treeDetail) ready() bool {
	return !d.stale && d.task != nil && d.task.data != nil && !d.task.loading() && d.err == nil
}

func (v *projectView) treeDetailFocused() bool {
	return v.tab == tabTree && v.detail.focused
}

func (v *projectView) showingTreeDetail() bool {
	_, right := v.treeWidths(v.width)
	return v.tab == tabTree && (v.detail.focused || right > 0)
}

func (v *projectView) treeWidths(width int) (left, right int) {
	remaining := width - v.tree.minWidth - 1 - treeDetailMinimum
	if len(v.tree.nodes) == 0 || remaining < 0 {
		return width, 0
	}
	return v.tree.minWidth + remaining/2, treeDetailMinimum + (remaining+1)/2
}

func (v *projectView) syncTreeDetail(refresh bool) tea.Cmd {
	d := &v.detail
	tgt := v.rowTarget()
	if tgt == nil || (d.task != nil && d.task.tgt.ID != tgt.ID) {
		*d = treeDetail{}
	}
	if tgt == nil {
		return nil
	}
	// A preview still waiting for its debounce should use the new row when it settles.
	refresh = refresh && d.task != nil && (d.task.loading() || d.task.data != nil || d.err != nil)
	if !v.showingTreeDetail() {
		d.pending = nil
		if refresh {
			d.stale = true
			d.task.loader = NewLoader()
		}
		return nil
	}
	if d.task == nil {
		d.task = newTaskView(v.env, *tgt)
	}
	// An accepted forest reload may supply a different checkout for the same ID.
	if d.stale || refresh || (d.focused && !d.ready() && !d.task.loading() && d.err == nil) {
		return v.loadTreeDetail(*tgt)
	}
	if d.pending != nil || d.task.loading() || d.task.data != nil || d.err != nil {
		return nil
	}
	msg := &treePreviewMsg{task: d.task}
	d.pending = msg
	return tea.Tick(paneDebounce, func(time.Time) tea.Msg { return msg })
}

func (v *projectView) loadTreeDetail(tgt target) tea.Cmd {
	v.detail.pending, v.detail.err, v.detail.stale = nil, nil, false
	return v.detail.task.load(tgt)
}

func (v *projectView) updateTreePreview(msg *treePreviewMsg) tea.Cmd {
	if v.tab != tabTree || v.detail.pending != msg || v.detail.task != msg.task {
		return nil
	}
	if tgt := v.rowTarget(); tgt != nil && tgt.ID == msg.task.tgt.ID {
		return v.loadTreeDetail(*tgt)
	}
	return nil
}

func (v *projectView) updateTreeDetail(msg loadMsg) tea.Cmd {
	d := &v.detail
	if v.tab != tabTree || d.task == nil || msg.loader != d.task.loader.ID() || d.task.tgt.ID != v.treeSelection() {
		return nil
	}
	if msg.gen == d.task.loader.gen && !msg.background {
		d.err = msg.err
	}
	_, cmd := d.task.update(msg)
	return cmd
}

func (v *projectView) openTreeTask() tea.Cmd {
	if v.rowTarget() == nil {
		return nil
	}
	v.detail.focused = true
	return v.syncTreeDetail(false)
}

func (v *projectView) detailKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch {
	case key.Matches(msg, keys.Back, keys.TreeDetailBack):
		v.detail.focused = false
		return v.syncTreeDetail(false), true
	case key.Matches(msg, keys.Filter):
		v.detail.focused = false
		return nil, false
	case key.Matches(msg, keys.Tab, keys.ShiftTab, keys.Tree, keys.Digits):
		return nil, false
	case key.Matches(msg, keys.Enter) && !v.detail.ready():
		return nil, true
	default:
		_, cmd := v.detail.task.update(msg)
		return cmd, true
	}
}

func (v *projectView) renderTree(width, height int, now time.Time) string {
	left, right := v.treeWidths(width)
	if right == 0 {
		if v.detail.focused {
			return fitPane(width, height, v.renderTreeTask(width, height))
		}
		return v.renderAt(width, height, now)
	}
	s := v.env.Styles
	title := "Tree"
	if !v.detail.focused {
		title += " [focus]"
	}
	tree := s.Header.Render(title) + "\n" + v.renderAt(left, max(0, height-1), now)
	gutter := strings.TrimSuffix(strings.Repeat(s.Rule(v.prefix).Render("│")+"\n", max(0, height)), "\n")
	return lipgloss.JoinHorizontal(lipgloss.Top, fitPane(left, height, tree), gutter, fitPane(right, height, v.renderTreeTask(right, height)))
}

func (v *projectView) renderTreeTask(width, height int) string {
	s, d := v.env.Styles, &v.detail
	title := "Task"
	if d.focused {
		title += " [focus]"
	}
	if d.task != nil {
		title += " " + d.task.tgt.ID
	}
	content := ""
	switch {
	case d.task == nil:
		content = s.Muted.Render("No task selected")
	case d.err != nil:
		content = s.Error.Render(d.task.tgt.ID + ": " + d.err.Error())
	default:
		content = d.task.render(width, max(1, height-1))
	}
	return s.Header.Render(title) + "\n" + content
}

func fitPane(width, height int, content string) string {
	return lipgloss.NewStyle().Width(width).MaxWidth(width).MaxHeight(height).Render(content)
}
