package ui

// The constructors main needs, exported without exposing the view internals.

type View = view
type Target = target

func NewProjectsView(env *Env) View               { return newProjectsView(env) }
func NewProjectView(env *Env, prefix string) View { return newProjectView(env, prefix) }
func NewPendingView(env *Env, prefix string) View { return newPendingView(env, prefix) }
func NewTaskView(env *Env, t Target) View         { return newTaskView(env, t) }

func NewProjectViewForTask(env *Env, t Target) View {
	v := newProjectView(env, t.Prefix)
	v.tree.entryID = t.ID
	return v
}
