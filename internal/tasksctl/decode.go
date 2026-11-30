package tasksctl

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

func requireKeys(raw []byte, keys ...string) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return &Error{Kind: "decode", Detail: fmt.Sprintf("not a JSON object: %v", err)}
	}
	var missing, null []string
	for _, key := range keys {
		nonNull := strings.HasPrefix(key, "!")
		key = strings.TrimPrefix(key, "!")
		value, ok := obj[key]
		if !ok {
			missing = append(missing, key)
		} else if nonNull && string(bytes.TrimSpace(value)) == "null" {
			null = append(null, key)
		}
	}
	var problems []string
	if len(missing) > 0 {
		problems = append(problems, "missing "+strings.Join(missing, ", "))
	}
	if len(null) > 0 {
		problems = append(problems, "null "+strings.Join(null, ", "))
	}
	if len(problems) > 0 {
		return &Error{Kind: "decode", Detail: "response " + strings.Join(problems, "; ")}
	}
	return nil
}
func decodeInto(raw []byte, into any, keys ...string) error {
	if err := requireKeys(raw, keys...); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return &Error{Kind: "decode", Detail: err.Error()}
	}
	return nil
}

// Task optional fields and empty collections may be omitted by the sparse JSON contract.
// Only required scalars and response containers are presence-checked.
var (
	rowKeys    = []string{"!id", "!title", "!status", "!priority", "!updated", "!child_count", "!open_descendant_count"}
	parkedKeys = []string{"!id", "!title", "!park"}
	taskKeys   = []string{"!id", "!title", "!status", "!priority", "!parallel", "!created", "!updated", "!body"}
	claimKeys  = []string{"!owner", "!session", "!host", "!worktree", "!started", "!seen", "!live"}
	parkKeys   = []string{"!at", "!next_step", "!waiting_on", "!session", "!owner", "!host", "!worktree"}
	projKeys   = []string{"!prefix", "!root", "!reachable", "counts", "total", "last_activity"}
	countKeys  = []string{"!idea", "!todo", "!doing", "!blocked", "!shelved", "!done", "!dropped"}
	perKeys    = []string{"!every", "!due_now"}
	relKeys    = []string{"!id", "!title", "!status"}
	depKeys    = []string{"!id", "!resolved"}
	noteKeys   = []string{"!at", "!by", "!text"}
	escKeys    = []string{"!level", "!at", "!session"}
)

func (r *Row) UnmarshalJSON(raw []byte) error {
	type plain Row
	return decodeInto(raw, (*plain)(r), rowKeys...)
}
func (n *TreeNode) UnmarshalJSON(raw []byte) error {
	var row Row
	if err := row.UnmarshalJSON(raw); err != nil {
		return err
	}
	var branch struct {
		Children []TreeNode `json:"children"`
	}
	if err := json.Unmarshal(raw, &branch); err != nil {
		return err
	}
	*n = TreeNode{Row: row, Children: branch.Children}
	return nil
}
func (p *ParkedRow) UnmarshalJSON(raw []byte) error {
	type plain ParkedRow
	return decodeInto(raw, (*plain)(p), parkedKeys...)
}
func (t *Task) UnmarshalJSON(raw []byte) error {
	type plain Task
	return decodeInto(raw, (*plain)(t), taskKeys...)
}
func (c *ClaimInfo) UnmarshalJSON(raw []byte) error {
	type plain ClaimInfo
	return decodeInto(raw, (*plain)(c), claimKeys...)
}
func (p *ParkInfo) UnmarshalJSON(raw []byte) error {
	type plain ParkInfo
	return decodeInto(raw, (*plain)(p), parkKeys...)
}
func (p *Project) UnmarshalJSON(raw []byte) error {
	type plain Project
	if err := decodeInto(raw, (*plain)(p), projKeys...); err != nil {
		return err
	}
	if p.Color != nil && !validRGB(*p.Color) {
		return &Error{Kind: "decode", Detail: "project color must be #RRGGBB"}
	}
	if p.Color256 != nil && (p.Color == nil || *p.Color256 < 16 || *p.Color256 > 255) {
		return &Error{Kind: "decode", Detail: "project color_256 requires color and an index in 16..255"}
	}
	if p.IDColor != nil && (p.Color == nil || !validRGB(*p.IDColor)) {
		return &Error{Kind: "decode", Detail: "project id_color requires color and a #RRGGBB value"}
	}
	return nil
}

func validRGB(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	_, err := hex.DecodeString(value[1:])
	return err == nil
}
func (c *Counts) UnmarshalJSON(raw []byte) error {
	type plain Counts
	return decodeInto(raw, (*plain)(c), countKeys...)
}
func (p *Periodic) UnmarshalJSON(raw []byte) error {
	type plain Periodic
	return decodeInto(raw, (*plain)(p), perKeys...)
}
func (r *Relation) UnmarshalJSON(raw []byte) error {
	type plain Relation
	return decodeInto(raw, (*plain)(r), relKeys...)
}
func (d *Dependency) UnmarshalJSON(raw []byte) error {
	type plain Dependency
	return decodeInto(raw, (*plain)(d), depKeys...)
}
func (n *Note) UnmarshalJSON(raw []byte) error {
	type plain Note
	return decodeInto(raw, (*plain)(n), noteKeys...)
}
func (e *Escalation) UnmarshalJSON(raw []byte) error {
	type plain Escalation
	return decodeInto(raw, (*plain)(e), escKeys...)
}
func (t *Tag) UnmarshalJSON(raw []byte) error {
	type plain Tag
	return decodeInto(raw, (*plain)(t), "!tag", "meaning", "!count", "!projects")
}

func (a *ActionExplanation) UnmarshalJSON(raw []byte) error {
	type plain ActionExplanation
	if err := decodeInto(raw, (*plain)(a), "!action", "!actor", "!available", "!reasons", "!signals"); err != nil {
		return err
	}
	switch a.Action {
	case "answer":
		return requireKeys(raw, "!subject")
	case "curate":
		return requireKeys(raw, "!window")
	default:
		return nil
	}
}

func (e *ActionEvidence) UnmarshalJSON(raw []byte) error {
	type plain ActionEvidence
	return decodeInto(raw, (*plain)(e), "!code", "!evidence")
}

func (d *DecisionData) UnmarshalJSON(raw []byte) error {
	type plain DecisionData
	return decodeInto(raw, (*plain)(d), "!kind", "!origin", "!text")
}

func (r *ResolutionData) UnmarshalJSON(raw []byte) error {
	type plain ResolutionData
	return decodeInto(raw, (*plain)(r), "!outcome", "!text", "!source")
}

func (r *LogicalResolution) UnmarshalJSON(raw []byte) error {
	type plain LogicalResolution
	return decodeInto(raw, (*plain)(r), "!id", "!type", "!at", "!by", "!subject", "!data")
}

func (r *OpenDependentRow) UnmarshalJSON(raw []byte) error {
	type plain OpenDependentRow
	return decodeInto(raw, (*plain)(r), "!id", "!title")
}

func (o *OpenDependents) UnmarshalJSON(raw []byte) error {
	type plain OpenDependents
	return decodeInto(raw, (*plain)(o), "!tasks", "!complete", "!unavailable_projects", "!observed_at")
}

func (d *LogicalDecision) UnmarshalJSON(raw []byte) error {
	type plain LogicalDecision
	return decodeInto(raw, (*plain)(d), "!id", "!type", "!at", "!by", "!subject", "!data", "!state", "!open_dependents")
}

func (r *PendingTaskRef) UnmarshalJSON(raw []byte) error {
	type plain PendingTaskRef
	return decodeInto(raw, (*plain)(r), "!id", "!title", "!status", "!project")
}

func (c *PendingCoverage) UnmarshalJSON(raw []byte) error {
	type plain PendingCoverage
	return decodeInto(raw, (*plain)(c), "!complete", "!unavailable_projects")
}

func (i *PendingItem) UnmarshalJSON(raw []byte) error {
	type plain PendingItem
	if err := decodeInto(raw, (*plain)(i), "!type", "!task", "opened_at", "age_seconds"); err != nil {
		return err
	}
	switch i.Type {
	case "decision":
		return requireKeys(raw, "!decision")
	case "legacy_wait":
		return requireKeys(raw, "!source")
	default:
		return &Error{Kind: "decode", Detail: fmt.Sprintf("unknown pending item type %q", i.Type)}
	}
}

func (o *DecisionOut) UnmarshalJSON(raw []byte) error {
	type plain DecisionOut
	return decodeInto(raw, (*plain)(o), "!id", "!action", "!replayed", "!decision", "!warnings")
}
