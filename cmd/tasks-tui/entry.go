package main

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/khughitt/tasks-tui/internal/ui"
)

var idRe = regexp.MustCompile(`^([a-z0-9]+)-([0-9a-f]{6})$`)

// resolveStart picks the views that open for an argument, --all, or the cwd (startup
// and checkout selection, docs/tasks-contract.md). Warnings from the lookups it makes
// are dropped: the views it opens make the same calls on their first load and report
// them.
func resolveStart(ctx context.Context, env *ui.Env, arg string, all bool, cwd string) ([]ui.View, error) {
	projects := ui.NewProjectsView(env)
	if all {
		return []ui.View{projects}, nil
	}
	if arg == "" {
		if prefix := prefixOfCwd(env.Roots, cwd); prefix != "" {
			return []ui.View{projects, ui.NewProjectView(env, prefix)}, nil
		}
		return []ui.View{projects}, nil
	}
	if _, ok := env.Roots[arg]; ok {
		return []ui.View{projects, ui.NewProjectView(env, arg)}, nil
	}
	m := idRe.FindStringSubmatch(arg)
	if m == nil {
		return nil, fmt.Errorf("%q is neither a registered prefix nor a task id", arg)
	}
	prefix := m[1]
	root, ok := env.Roots[prefix]
	if !ok {
		return nil, fmt.Errorf("%s: prefix %q is not registered", arg, prefix)
	}
	tgt := ui.Target{ID: arg, Prefix: prefix}
	parked, err := env.Client.Parked(ctx, prefix)
	if err != nil {
		return nil, err
	}
	found := false
	for _, row := range parked.Tasks {
		if row.ID == arg {
			tgt.Title, tgt.Park, tgt.Claim, found = row.Title, row.Park, row.Claim, true
			tgt.Unresolved = row.Unresolved()
			break
		}
	}
	if !found {
		res, err := env.Client.Show(ctx, root, arg)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", arg, err)
		}
		tgt.Title, tgt.Park, tgt.Claim = res.Task.Title, res.Park, res.Claim
	}
	return []ui.View{projects, ui.NewProjectViewForTask(env, tgt), ui.NewTaskView(env, tgt)}, nil
}

func prefixOfCwd(roots map[string]string, cwd string) string {
	canon := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	c := canon(cwd)
	best, bestLen := "", 0
	for prefix, root := range roots {
		r := canon(root)
		if (c == r || strings.HasPrefix(c, r+string(filepath.Separator))) && len(r) > bestLen {
			best, bestLen = prefix, len(r)
		}
	}
	return best
}
