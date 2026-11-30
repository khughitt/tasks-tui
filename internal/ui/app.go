package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/khughitt/tasks-tui/internal/tasksctl"
)

type Options struct {
	Refresh           time.Duration
	ColorQueryTimeout time.Duration
	Stack             []view
}

const chordTimeout = 900 * time.Millisecond

type chordState struct {
	prefix   string
	deadline time.Time
}
type chordExpireMsg struct{ deadline time.Time }

type App struct {
	env                        *Env
	opts                       Options
	stack                      []view
	overlay                    overlay
	log                        Log
	legend, showLog            bool
	logOff, width, height      int
	spinner                    spinner.Model
	legendVP                   viewport.Model
	spinning                   bool
	colorsQueried, colorNotice bool
	colorGeneration            uint64
	chord                      chordState
}

func New(env *Env, opts Options) *App {
	return &App{env: env, opts: opts, stack: opts.Stack, spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot)), legendVP: viewport.New()}
}
func (a *App) top() view { return a.stack[len(a.stack)-1] }
func (a *App) Init() tea.Cmd {
	a.spinning = true
	return tea.Batch(a.top().reload(), a.tick(), a.spinner.Tick)
}
func (a *App) tick() tea.Cmd {
	if a.opts.Refresh <= 0 {
		return nil
	}
	return tea.Tick(a.opts.Refresh, func(time.Time) tea.Msg { return tickMsg{} })
}
func (a *App) push(v view) tea.Cmd {
	a.stack = append(a.stack, v)
	return a.resumeTop()
}
func (a *App) resumeTop() tea.Cmd {
	v := a.top()
	if p, ok := v.(*projectView); ok {
		p.width = a.width
	}
	return v.reload()
}
func (a *App) pop() tea.Cmd {
	if len(a.stack) == 1 {
		return nil
	}
	a.stack = a.stack[:len(a.stack)-1]
	return a.resumeTop()
}

func (a *App) Update(raw tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := raw.(spinner.TickMsg); ok {
		if !a.top().loading() {
			a.spinning = false
			return a, nil
		}
		var cmd tea.Cmd
		a.spinner, cmd = a.spinner.Update(msg)
		return a, cmd
	}
	m, cmd := a.update(raw)
	if !a.spinning && a.top().loading() {
		a.spinning = true
		cmd = tea.Batch(cmd, a.spinner.Tick)
	}
	return m, cmd
}

func (a *App) update(raw tea.Msg) (tea.Model, tea.Cmd) {
	if cmd, handled := a.updateTheme(raw); handled {
		return a, cmd
	}
	switch msg := raw.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return a, a.toTop(msg)
	case tickMsg:
		return a, tea.Batch(a.top().reload(), a.tick())
	case pushMsg:
		return a, a.push(msg.v)
	case loadMsg:
		cmds := make([]tea.Cmd, 0, len(a.stack))
		for i, v := range a.stack {
			msg.background = i != len(a.stack)-1
			nv, cmd := v.update(msg)
			a.stack[i] = nv
			cmds = append(cmds, cmd)
		}
		if a.overlay != nil {
			var cmd tea.Cmd
			a.overlay, cmd = a.overlay.update(msg)
			cmds = append(cmds, cmd)
		}
		return a, tea.Batch(cmds...)
	case noticesMsg:
		for _, notice := range msg {
			a.log.Add(notice.Level, notice.Text)
		}
		return a, nil
	case writeMsg:
		return a, a.afterWrite(msg)
	case parkShowMsg:
		return a, a.afterParkShow(msg)
	case openDecisionMsg:
		a.overlay = a.decisionSelectorOverlay(msg.tgt, msg.decisions)
		return a, nil
	case setOverlayMsg:
		a.overlay = msg.o
		return a, nil
	case decisionWriteMsg:
		return a, a.afterDecisionWrite(msg)
	case formSubmitMsg:
		if a.top() != msg.form {
			return a, nil
		}
		if msg.err != nil {
			return a, a.toTop(msg)
		}
		a.log.AddWarnings(msg.action, msg.warnings)
		a.log.Add(LevelInfo, msg.action)
		return a, a.pop()
	case formCloseMsg:
		return a, a.pop()
	case launchMsg:
		if msg.err != nil {
			a.log.Add(LevelError, "launch: "+msg.err.Error())
			return a, nil
		}
		text := fmt.Sprintf("launched %s on %s in %s", msg.harness, msg.id, msg.dir)
		if msg.noPrompt {
			text += " (no initial prompt; prompt copied)"
			a.log.Add(LevelInfo, text)
			return a, tea.SetClipboard(msg.prompt)
		}
		a.log.Add(LevelInfo, text)
		return a, nil
	case chordExpireMsg:
		if a.chord.prefix != "" && a.chord.deadline.Equal(msg.deadline) {
			a.chord = chordState{}
		}
		return a, nil
	case tea.PasteMsg:
		if a.overlay != nil {
			var cmd tea.Cmd
			a.overlay, cmd = a.overlay.update(msg)
			return a, cmd
		}
		return a, a.toTop(msg)
	case tea.KeyPressMsg:
		a.log.Dismiss()
		if a.overlay != nil {
			var cmd tea.Cmd
			a.overlay, cmd = a.overlay.update(msg)
			return a, cmd
		}
		if a.top().capturing() {
			return a, a.toTop(msg)
		}
		return a, a.key(msg)
	}
	return a, a.toTop(raw)
}

func (a *App) toTop(msg tea.Msg) tea.Cmd {
	v, cmd := a.top().update(msg)
	a.stack[len(a.stack)-1] = v
	return cmd
}

func (a *App) Messages() []Message { return a.log.Entries }

func (a *App) key(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.String() == "ctrl+c":
		return tea.Quit
	case a.legend || a.showLog:
		if key.Matches(msg, keys.Back, keys.Help, keys.Log, keys.Quit) {
			a.legend, a.showLog = false, false
			return nil
		}
		switch {
		case key.Matches(msg, keys.Up):
			if a.showLog && a.logOff > 0 {
				a.logOff--
			}
			a.legendVP.ScrollUp(1)
		case key.Matches(msg, keys.Down):
			if a.showLog {
				a.logOff++
			}
			a.legendVP.ScrollDown(1)
		case key.Matches(msg, keys.PageUp):
			a.legendVP.PageUp()
		case key.Matches(msg, keys.PageDown):
			a.legendVP.PageDown()
		}
		return nil
	}
	if p, ok := a.top().(*projectView); ok && p.treeDetailFocused() && key.Matches(msg, keys.Back) {
		a.chord = chordState{}
		return a.toTop(msg)
	}
	if a.chord.prefix != "" {
		msg = tea.KeyPressMsg{Text: a.chord.prefix + " " + msg.String()}
		a.chord = chordState{}
	} else if slices.Contains(chordPrefixes, msg.String()) {
		a.chord = chordState{prefix: msg.String(), deadline: time.Now().Add(chordTimeout)}
		deadline := a.chord.deadline
		return tea.Tick(chordTimeout, func(time.Time) tea.Msg { return chordExpireMsg{deadline} })
	}
	switch {
	case key.Matches(msg, keys.Quit):
		return tea.Quit
	case key.Matches(msg, keys.Help):
		a.legend = true
		a.legendVP.GotoTop()
	case key.Matches(msg, keys.Log):
		a.showLog = true
		// The body less the status line, the messages header, and the warnings section.
		a.logOff = max(0, len(a.log.Entries)-(a.height-2-len(a.consoleWarnings())))
	case key.Matches(msg, keys.Reload):
		return a.top().reload()
	case key.Matches(msg, keys.Back):
		return a.pop()
	case key.Matches(msg, keys.Add):
		return a.openAdd()
	case key.Matches(msg, keys.Edit):
		return a.openEdit()
	case key.Matches(msg, keys.Launch):
		return a.launch(msg.String())
	case key.Matches(msg, keys.Start):
		return a.startTarget(false)
	case key.Matches(msg, keys.Park):
		return a.openPark()
	case key.Matches(msg, keys.Done):
		return a.openDone()
	case key.Matches(msg, keys.Drop):
		return a.openDrop()
	default:
		return a.toTop(msg)
	}
	return nil
}

func (a *App) afterWrite(msg writeMsg) tea.Cmd {
	if msg.err != nil {
		var taskErr *tasksctl.Error
		if errors.As(msg.err, &taskErr) && taskErr.Kind == "claimed" && msg.action == "start" && !msg.force {
			return a.openForce(msg.tgt, taskErr.Detail)
		}
		if msg.action == "park" && msg.parkSpec != nil && msg.parkSpec.DecisionID != "" {
			return a.openParkRetry(msg.tgt, *msg.parkSpec, msg.err.Error())
		}
		a.log.Add(LevelError, msg.action+" "+msg.tgt.ID+": "+msg.err.Error())
		return nil
	}
	a.log.AddWarnings(msg.action+" "+msg.tgt.ID, msg.res.Warnings)
	a.log.Add(LevelInfo, msg.action+" "+msg.tgt.ID)
	return a.top().reload()
}

func (a *App) View() tea.View { v := tea.NewView(a.render()); v.AltScreen = true; return v }
func (a *App) render() string {
	if a.width == 0 {
		return ""
	}
	status := a.statusLine()
	bottom := status
	if a.overlay != nil {
		rule := a.env.Styles.Base
		if p := a.top().project(); p != "" {
			rule = a.env.Styles.Rule(p)
		}
		bottom = rule.Render(strings.Repeat("─", a.width)) + "\n" + a.overlay.render(a.width) + "\n" + status
	}
	bodyHeight := a.height - lipgloss.Height(bottom)
	var body string
	switch {
	case a.legend:
		body = a.renderLegend(a.width, bodyHeight)
	case a.showLog:
		body = a.renderLog(bodyHeight)
	default:
		body = a.top().render(a.width, bodyHeight)
	}
	body = lipgloss.NewStyle().Height(bodyHeight).MaxHeight(bodyHeight).Render(body)
	return body + "\n" + bottom
}

// renderLegend draws the key legend: a centred framed panel, or a top-placed scrolling one
// when the content is taller than the body.
func (a *App) renderLegend(width, height int) string {
	s := a.env.Styles
	inner := max(1, width-6)
	content := s.Header.Render("keys") + "\n\n" + legendContent(s, inner)
	if lipgloss.Height(content)+4 <= height && lipgloss.Width(content)+6 <= width {
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, s.Frame.Render(content))
	}
	a.legendVP.SetWidth(min(inner, lipgloss.Width(content)))
	a.legendVP.SetHeight(max(1, height-4))
	a.legendVP.SetContent(content)
	body := s.Frame.BorderBottom(false).Render(a.legendVP.View())
	w := lipgloss.Width(body)
	bottom := "╰" + strings.Repeat("─", max(0, w-2)) + "╯"
	if !a.legendVP.AtBottom() {
		const more = " ↓ more "
		bottom = "╰" + strings.Repeat("─", max(0, w-2-lipgloss.Width(more))) + more + "╯"
	}
	return body + "\n" + s.Base.Render(bottom)
}
func (a *App) statusLine() string {
	s := a.env.Styles
	hint := s.Base.Render("? keys")
	if a.chord.prefix != "" {
		hint = a.chordHint()
	}
	if a.width <= 0 {
		return ""
	}
	if n := len(a.top().warnings()); n > 0 {
		hint = s.Warning.Render(fmt.Sprintf("⚠ %d", n)) + "  " + hint
	}
	hintWidth := lipgloss.Width(hint)
	if a.width <= hintWidth {
		return ansi.Truncate(hint, a.width, "")
	}
	var left string
	if m := a.log.Current(); m != nil {
		left = noticeText(s, *m)
	} else {
		crumbs := make([]string, len(a.stack))
		for i, v := range a.stack {
			crumbs[i] = v.title()
		}
		left = s.Base.Render(strings.Join(crumbs, " › "))
		if a.spinning {
			left = s.Accent(a.top().project()).Render(a.spinner.View()) + " " + left
		}
	}
	maxLeft := a.width - hintWidth - 1
	if lipgloss.Width(left) > maxLeft {
		left = ansi.Truncate(left, maxLeft, "")
	}
	gap := a.width - lipgloss.Width(left) - hintWidth
	return left + strings.Repeat(" ", gap) + hint
}

// chordHint is the status line's hint while a chord prefix is pending: the prefix, and
// for a launch prefix the configured harnesses' second keys, for a sort prefix the top
// view's second keys and the direction they sort.
func (a *App) chordHint() string {
	s := a.env.Styles
	hint := s.Bold.Render(a.chord.prefix + " …")
	choice := func(key, label string) string { return "  " + s.Bold.Render(key) + s.Base.Render(" "+label) }
	if a.chord.prefix == "c" {
		hint += s.Base.Render(" launch")
		for _, b := range launchKeys {
			if b.harness == "" {
				hint += choice(strings.TrimPrefix(b.seq, "c "), "pick")
			} else if _, ok := a.env.Config.Launch.Harness[b.harness]; ok {
				hint += choice(strings.TrimPrefix(b.seq, "c "), b.harness)
			}
		}
		return hint
	}
	var table []sortBinding
	switch v := a.top().(type) {
	case *projectsView:
		table = projectsSort
	case *projectView:
		if v.tab != tabTree {
			table = tasksSort
		}
	}
	if table == nil || (a.chord.prefix != "s" && a.chord.prefix != "S") {
		return hint
	}
	arrow := "↑"
	if a.chord.prefix == "S" {
		arrow = "↓"
	}
	hint += s.Base.Render(" sort " + arrow)
	for _, c := range sortChoices(table) {
		hint += choice(c.key, c.column)
	}
	return hint
}

func noticeText(s *Styles, m Message) string {
	switch m.Level {
	case LevelError:
		return s.Error.Render("✗ " + m.Text)
	case LevelWarning:
		return s.Warning.Render("⚠ " + m.Text)
	default:
		return s.Info.Render("· " + m.Text)
	}
}

// consoleWarnings is the console's warnings section: a header, each of the top
// view's warnings wrapped to the width so it reads whole, and a blank separator;
// nothing when the view has none.
func (a *App) consoleWarnings() []string {
	ws := a.top().warnings()
	if len(ws) == 0 {
		return nil
	}
	s := a.env.Styles
	lines := []string{s.Header.Render("warnings — " + a.top().title())}
	for _, w := range ws {
		lines = append(lines, strings.Split(lipgloss.NewStyle().Width(a.width).Render(noticeText(s, Message{LevelWarning, w})), "\n")...)
	}
	return append(lines, "")
}

// renderLog is the console (messages and warnings, docs/guide.md): the top view's
// current warnings, then the session's message history.
func (a *App) renderLog(height int) string {
	s := a.env.Styles
	lines := a.consoleWarnings()
	lines = append(lines, s.Header.Render("messages")+s.Base.Render("  (newest last; j/k scroll; esc close)"))
	if a.logOff > len(a.log.Entries) {
		a.logOff = len(a.log.Entries)
	}
	for _, m := range a.log.Entries[a.logOff:] {
		lines = append(lines, lipgloss.NewStyle().MaxWidth(a.width).Render(noticeText(a.env.Styles, m)))
		if len(lines) >= height {
			break
		}
	}
	return strings.Join(lines, "\n")
}
