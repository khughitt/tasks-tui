package ui

import (
	"strings"
	"time"

	"github.com/khughitt/tasks-tui/internal/tasksctl"
)

type treeNode struct {
	row      rowView
	parent   *treeNode
	children []*treeNode
}

type projectTree struct {
	grouped, ungrouped []*treeNode
	nodes              map[string]*treeNode
	folds              map[string]bool
	entryID            string
	minWidth           int
	matches, heading   int
}

func (t *projectTree) replace(forest []tasksctl.TreeNode, prime tasksctl.PrimeResult) {
	markers := make(map[string]target)
	add := func(id string, park *tasksctl.ParkInfo, claim *tasksctl.ClaimInfo) {
		m := markers[id]
		if m.Park == nil {
			m.Park = park
		}
		if m.Claim == nil {
			m.Claim = claim
		}
		markers[id] = m
	}
	for _, row := range prime.Parked {
		add(row.ID, row.Park, row.Claim)
	}
	for _, rows := range [][]tasksctl.Row{prime.Doing, prime.Ready} {
		for _, row := range rows {
			add(row.ID, row.Park, row.Claim)
		}
	}

	t.grouped, t.ungrouped = nil, nil
	t.nodes = make(map[string]*treeNode)
	var convert func(tasksctl.TreeNode, *treeNode) *treeNode
	convert = func(src tasksctl.TreeNode, parent *treeNode) *treeNode {
		row := fromRow(src.Row)
		row.tree = true
		row.goal = src.Row.ChildCount > 0 || row.Open > 0 || len(src.Children) > 0
		m := markers[row.ID]
		row.Park, row.Claim = m.Park, m.Claim
		node := &treeNode{row: row, parent: parent}
		t.nodes[row.ID] = node
		for _, child := range src.Children {
			node.children = append(node.children, convert(child, node))
		}
		return node
	}
	for _, src := range forest {
		node := convert(src, nil)
		if len(node.children) > 0 {
			t.grouped = append(t.grouped, node)
		} else {
			t.ungrouped = append(t.ungrouped, node)
		}
	}
	for id := range t.folds {
		if node := t.nodes[id]; node == nil || len(node.children) == 0 {
			delete(t.folds, id)
		}
	}
}

func (t *projectTree) expanded(node *treeNode) bool {
	if open, exists := t.folds[node.row.ID]; exists {
		return open
	}
	return node.parent == nil
}

func (t *projectTree) setExpanded(node *treeNode, open bool) {
	if t.folds == nil {
		t.folds = make(map[string]bool)
	}
	t.folds[node.row.ID] = open
}

func (t *projectTree) reveal(id string) {
	for node := t.nodes[id]; node != nil && node.parent != nil; node = node.parent {
		t.setExpanded(node.parent, true)
	}
}

func (t *projectTree) path(id string) []string {
	var path []string
	for node := t.nodes[id]; node != nil; node = node.parent {
		path = append(path, node.row.ID)
	}
	return path
}

func (t *projectTree) visible(rows []rowView, filter string) []rowView {
	rows = rows[:0]
	t.matches, t.heading = 0, -1
	needle := strings.ToLower(filter)
	var included map[*treeNode]bool
	if needle != "" {
		included = make(map[*treeNode]bool)
		for _, node := range t.nodes {
			if !node.row.matches(needle) {
				continue
			}
			t.matches++
			for ancestor := node; ancestor != nil && !included[ancestor]; ancestor = ancestor.parent {
				included[ancestor] = true
			}
		}
	}
	visible := func(node *treeNode) bool { return needle == "" || included[node] }
	var appendRows func([]*treeNode, string)
	appendRows = func(nodes []*treeNode, guide string) {
		last := len(nodes) - 1
		for last >= 0 && !visible(nodes[last]) {
			last--
		}
		for i, node := range nodes[:last+1] {
			if !visible(node) {
				continue
			}
			row := node.row
			descendantGuide := guide
			if node.parent != nil {
				row.guide = guide
				if i == last {
					row.elbow = "└─ "
					descendantGuide += "   "
				} else {
					row.elbow = "├─ "
					descendantGuide += "│  "
				}
			}
			open := t.expanded(node)
			if needle != "" {
				open = false
				for _, child := range node.children {
					if included[child] {
						open = true
						break
					}
				}
			}
			if len(node.children) > 0 {
				if open {
					row.elbow += "▾ "
				} else {
					row.elbow += "▸ "
				}
			}
			rows = append(rows, row)
			if open {
				appendRows(node.children, descendantGuide)
			}
		}
	}
	appendRows(t.grouped, "")
	boundary := len(rows)
	appendRows(t.ungrouped, "")
	if boundary > 0 && boundary < len(rows) {
		t.heading = boundary
	}
	if needle == "" {
		t.matches = len(rows)
	}
	return rows
}

func (v *projectView) treeSelection() string {
	if v.sel >= 0 && v.sel < len(v.rows) {
		return v.rows[v.sel].ID
	}
	return ""
}

func (v *projectView) rebuildTree(preferred []string) {
	v.rows = v.tree.visible(v.rows, v.filter)
	if len(v.rows) == 0 {
		v.sel, v.offset = 0, 0
	} else {
		v.sel = min(v.sel, len(v.rows)-1)
	}
	v.shown[tabTree], v.hasCount[tabTree] = v.tree.matches, true
	for _, id := range preferred {
		for i, row := range v.rows {
			if row.ID == id {
				v.sel = i
				return
			}
		}
	}
}

func (v *projectView) acceptTree(d projectData) {
	id := v.treeSelection()
	preferred := v.tree.path(id)
	v.tree.replace(d.forest, d.prime)
	cells := make([][]cell, 0, len(v.tree.nodes))
	now := time.Now()
	for _, node := range v.tree.nodes {
		cells = append(cells, v.env.Styles.taskCells(node.row, now, false))
	}
	v.tree.minWidth = taskTable.minWidth(cells)
	if v.tree.entryID != "" {
		id = v.tree.entryID
		preferred = []string{id}
		v.tree.entryID = ""
	}
	if v.filter == "" {
		v.tree.reveal(id)
	}
	v.rebuildTree(preferred)
}

func (v *projectView) foldTree() {
	id := v.treeSelection()
	if node := v.tree.nodes[id]; v.filter == "" && node != nil && len(node.children) > 0 {
		v.tree.setExpanded(node, !v.tree.expanded(node))
		v.rebuildTree([]string{id})
	}
}
