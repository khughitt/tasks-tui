package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/khughitt/tasks-tui/internal/tasksctl"
)

type rowView struct {
	guide, elbow                                                  string
	tree, goal                                                    bool
	ID, Prefix, Title, Status, Size, Complexity, Process, Updated string
	LongTitle, Tldr                                               string
	Open                                                          int
	Priority                                                      *int
	Tags                                                          []string
	Claim                                                         *tasksctl.ClaimInfo
	Park                                                          *tasksctl.ParkInfo
	Periodic                                                      *tasksctl.Periodic
	Unresolved                                                    bool
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
func fromRow(r tasksctl.Row) rowView {
	p := r.Priority
	return rowView{ID: r.ID, Prefix: r.Prefix(), Title: r.Title, LongTitle: r.LongTitle, Tldr: r.Tldr, Status: r.Status, Priority: &p, Size: deref(r.Size), Complexity: deref(r.Complexity), Process: deref(r.Process), Updated: r.Updated, Tags: r.Tags, Open: r.OpenDescendantCount, Claim: r.Claim, Park: r.Park, Periodic: r.Periodic}
}
func fromParked(r tasksctl.ParkedRow) rowView {
	v := rowView{ID: r.ID, Prefix: r.Prefix(), Title: r.Title, LongTitle: r.LongTitle, Tldr: r.Tldr, Status: deref(r.Status), Priority: r.Priority, Size: deref(r.Size), Complexity: deref(r.Complexity), Process: deref(r.Process), Updated: deref(r.Updated), Tags: r.Tags, Claim: r.Claim, Park: r.Park, Unresolved: r.Unresolved()}
	if r.OpenDescendantCount != nil {
		v.Open = *r.OpenDescendantCount
	}
	return v
}
func (r rowView) target() target {
	return target{ID: r.ID, Title: r.Title, Tldr: r.Tldr, Prefix: r.Prefix, Park: r.Park, Claim: r.Claim, Unresolved: r.Unresolved}
}
func (r rowView) matches(needle string) bool {
	return strings.Contains(strings.ToLower(r.ID), needle) ||
		containsAny(needle, r.Title, r.LongTitle, r.Tldr) ||
		strings.Contains(strings.ToLower(strings.Join(r.Tags, " ")), needle)
}
func ago(iso string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return "?"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "h"
	case d < 14*24*time.Hour:
		return strconv.Itoa(int(d.Hours()/24)) + "d"
	default:
		return strconv.Itoa(int(d.Hours()/(24*7))) + "w"
	}
}
func pad(s string, w int) string {
	if n := lipgloss.Width(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

// taskTable holds the columns of every task list.
var taskTable = table{gap: 2, flexMin: 24, cols: []column{
	{key: "gutter", min: 2},
	{key: "id", label: "id", min: 2},
	{key: "prio", label: "P", min: 2},
	{key: "size", label: "sz", min: 2, drop: 2},
	{key: "cx", label: "cx", min: 4, drop: 3},
	{key: "proc", label: "proc", min: 7, drop: 4},
	{key: "status", label: "status", min: 6},
	{key: "age", label: "age", align: alignRight, min: 3, drop: 1},
	{key: "marks", min: 4},
	{key: "title", label: "title", min: 5, flex: true},
}}

func (s *Styles) taskCells(r rowView, now time.Time, selected bool) []cell {
	accent := s.Accent(r.Prefix)
	prio, prioStyle := "", s.Muted
	if r.Priority != nil {
		prio, prioStyle = "P"+strconv.Itoa(*r.Priority), s.PriorityStyle(*r.Priority)
	}
	status, statusStyle := r.Status, s.StatusStyle(r.Status)
	if r.Unresolved {
		status = "unresolved"
	}
	if r.Status == "doing" {
		statusStyle = statusStyle.Foreground(accent.GetForeground())
	}
	idStyle, titleStyle, tagStyle := accent, statusStyle, s.Tag
	if r.tree {
		idStyle = s.treeIDStyle(r.Prefix)
		if r.goal {
			idStyle = idStyle.Bold(true)
		}
		titleStyle = s.treeTitleStyle(r, now, selected)
		statusStyle = s.treeStatusStyle(r.Status)
		tagStyle = s.Muted
	}
	age := ago(r.Updated, now)
	marks := []span{{" ", s.Base}, {" ", s.Base}, {" ", s.Base}, {" ", s.Base}}
	var tail []span
	if len(r.Tags) > 0 {
		tail = append(tail, span{"[" + strings.Join(r.Tags, ", ") + "]", tagStyle})
	}
	if c := r.Claim; c != nil {
		style := s.Claim.Foreground(accent.GetForeground())
		glyph := "◆"
		if !c.Live {
			style, glyph = s.Stale, "◇"
		}
		marks[0] = span{glyph, style}
		tail = append(tail, span{c.Owner, style})
	}
	if p := r.Park; p != nil {
		style, who := s.ParkAgent, "agent"
		if p.WaitingOn == "user" {
			style, who = s.ParkUser, "user"
		}
		marks[1] = span{"⏸", style}
		tail = append(tail, span{who, style})
	}
	if r.Periodic != nil {
		marks[2] = span{"⟳", s.Periodic}
		tail = append(tail, span{r.Periodic.Every, s.Periodic})
	}
	if r.Open > 0 {
		marks[3] = span{"▸", s.Base}
		tail = append(tail, span{fmt.Sprintf("%d open", r.Open), s.Base})
	}
	return []cell{
		text(s.Base, "  "),
		text(idStyle, r.ID),
		text(prioStyle, prio),
		text(s.Base, r.Size),
		text(s.Base, r.Complexity),
		text(s.Base, r.Process),
		text(statusStyle, status),
		text(s.ageStyle(r.Updated, now, s.rowBackground(r.Prefix, selected)), age),
		{spans: marks},
		{spans: []span{{r.Title, titleStyle}}, tail: tail},
	}
}

type rowTable struct {
	s         *Styles
	rows      []rowView
	cells     [][]cell
	widths    []int
	width     int
	labels    map[string]string
	candidate string
	prefix    string
	now       time.Time
}

func (s *Styles) layoutRows(rows []rowView, width int, now time.Time) rowTable {
	return s.layoutRowsWithLabels(rows, width, now, nil)
}

func (s *Styles) layoutRowsWithLabels(rows []rowView, width int, now time.Time, labels map[string]string) rowTable {
	rt := rowTable{s: s, rows: rows, width: width, now: now, cells: make([][]cell, len(rows))}
	for i, r := range rows {
		rt.cells[i] = s.taskCells(r, now, false)
	}
	rt.widths = taskTable.widthsWithLabels(rt.cells, width, labels)
	rt.labels = labels
	return rt
}

func (rt *rowTable) addTreeGuides() {
	const maxElbowWidth = 5
	const segmentWidth = 3
	// Allow room for a branch marker when possible, while preserving space for the title.
	titleColumn := len(taskTable.cols) - 1
	titleWidth := rt.widths[titleColumn]
	budget := min(max(maxElbowWidth, titleWidth-taskTable.flexMin), titleWidth-taskTable.cols[titleColumn].min)
	if budget <= 0 {
		return
	}
	for i, row := range rt.rows {
		elbowWidth := lipgloss.Width(row.elbow)
		if elbowWidth == 0 || elbowWidth > budget {
			continue
		}
		guide := row.guide
		if excess := lipgloss.Width(guide) + elbowWidth - budget; excess > 0 {
			segments := (excess + segmentWidth - 1) / segmentWidth
			guide = ansi.TruncateLeft(guide, segments*segmentWidth, "")
		}
		id := &rt.cells[i][1]
		id.spans = append([]span{{guide + row.elbow, rt.s.treeGuideStyle(row.Prefix, false)}}, id.spans...)
	}
	rt.widths = taskTable.widthsWithLabels(rt.cells, rt.width, rt.labels)
}

func (rt rowTable) header() string {
	return fit(taskTable.headerWithCandidate(rt.widths, rt.s, rt.labels, rt.candidate, rt.prefix), rt.width, lipgloss.NewStyle())
}

func (rt rowTable) line(i int, selected bool) string {
	cells, base := rt.cells[i], lipgloss.NewStyle()
	if selected {
		prefix := rt.rows[i].Prefix
		selectedCells := rt.s.taskCells(rt.rows[i], rt.now, true)
		selectedCells[0] = text(rt.s.Gutter(prefix), "▌ ")
		if guides := cells[1].spans; len(guides) > 1 {
			guide := span{guides[0].text, rt.s.treeGuideStyle(prefix, true)}
			selectedCells[1].spans = append([]span{guide}, selectedCells[1].spans...)
		}
		cells = selectedCells
		base = rt.s.Surface(prefix)
	}
	return fit(taskTable.row(rt.widths, cells, base), rt.width, base)
}

func (rt rowTable) titleOffset() int { return max(0, taskTable.offset(rt.widths, "title")) }
