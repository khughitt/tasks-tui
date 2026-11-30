package tasksctl

type ClaimInfo struct {
	Owner    string `json:"owner"`
	Session  string `json:"session"`
	Host     string `json:"host"`
	PID      *int   `json:"pid"`
	Worktree string `json:"worktree"`
	Started  string `json:"started"`
	Seen     string `json:"seen"`
	Live     bool   `json:"live"`
}
type ParkInfo struct {
	At         string  `json:"at"`
	NextStep   string  `json:"next_step"`
	WaitingOn  string  `json:"waiting_on"`
	Reason     *string `json:"reason"`
	Needs      *string `json:"needs"`
	Minutes    *int    `json:"minutes"`
	DecisionID *string `json:"decision_id,omitempty"`
	Session    string  `json:"session"`
	Owner      string  `json:"owner"`
	Host       string  `json:"host"`
	Worktree   string  `json:"worktree"`
}
type Escalation struct {
	Level   string `json:"level"`
	At      string `json:"at"`
	Session string `json:"session"`
}
type Periodic struct {
	Every    string  `json:"every"`
	LastDone *string `json:"last_done"`
	Due      *string `json:"due"`
	DueNow   bool    `json:"due_now"`
}

type Row struct {
	ID                  string     `json:"id"`
	Title               string     `json:"title"`
	LongTitle           string     `json:"long_title,omitempty"`
	Tldr                string     `json:"tldr,omitempty"`
	Status              string     `json:"status"`
	Priority            int        `json:"priority"`
	Size                *string    `json:"size"`
	Complexity          *string    `json:"complexity"`
	Process             *string    `json:"process"`
	Owner               *string    `json:"owner"`
	Updated             string     `json:"updated"`
	Tags                []string   `json:"tags"`
	Parent              *string    `json:"parent"`
	ChildCount          int        `json:"child_count"`
	OpenDescendantCount int        `json:"open_descendant_count"`
	Claim               *ClaimInfo `json:"claim"`
	Park                *ParkInfo  `json:"park"`
	Periodic            *Periodic  `json:"periodic"`
}

func (r Row) Prefix() string        { return prefixOf(r.ID) }
func (r Row) LiveClaim() *ClaimInfo { return liveClaim(r.Claim) }

type ParkedRow struct {
	ID                  string      `json:"id"`
	Title               string      `json:"title"`
	LongTitle           string      `json:"long_title,omitempty"`
	Tldr                string      `json:"tldr,omitempty"`
	Status              *string     `json:"status"`
	Priority            *int        `json:"priority"`
	Size                *string     `json:"size"`
	Complexity          *string     `json:"complexity"`
	Process             *string     `json:"process"`
	Owner               *string     `json:"owner"`
	Updated             *string     `json:"updated"`
	Tags                []string    `json:"tags"`
	Parent              *string     `json:"parent"`
	ChildCount          *int        `json:"child_count"`
	OpenDescendantCount *int        `json:"open_descendant_count"`
	Claim               *ClaimInfo  `json:"claim"`
	Park                *ParkInfo   `json:"park"`
	Escalation          *Escalation `json:"escalation"`
	Phase               *string     `json:"phase"`
}

func (p ParkedRow) Prefix() string        { return prefixOf(p.ID) }
func (p ParkedRow) Unresolved() bool      { return p.Status == nil }
func (p ParkedRow) LiveClaim() *ClaimInfo { return liveClaim(p.Claim) }
func liveClaim(c *ClaimInfo) *ClaimInfo {
	if c != nil && c.Live {
		return c
	}
	return nil
}
func prefixOf(id string) string {
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == '-' {
			return id[:i]
		}
	}
	return id
}

type Counts struct {
	Idea    int `json:"idea"`
	Todo    int `json:"todo"`
	Doing   int `json:"doing"`
	Blocked int `json:"blocked"`
	Shelved int `json:"shelved"`
	Done    int `json:"done"`
	Dropped int `json:"dropped"`
}
type Project struct {
	Prefix       string  `json:"prefix"`
	Color        *string `json:"color,omitempty"`
	Color256     *int    `json:"color_256,omitempty"`
	IDColor      *string `json:"id_color,omitempty"`
	Root         string  `json:"root"`
	Reachable    bool    `json:"reachable"`
	Counts       *Counts `json:"counts"`
	Total        *int    `json:"total"`
	LastActivity *string `json:"last_activity"`
}
type Note struct {
	At   string `json:"at"`
	By   string `json:"by"`
	Text string `json:"text"`
}
type Task struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	LongTitle  string   `json:"long_title,omitempty"`
	Tldr       string   `json:"tldr,omitempty"`
	Status     string   `json:"status"`
	Priority   int      `json:"priority"`
	Size       *string  `json:"size"`
	Complexity *string  `json:"complexity"`
	Process    *string  `json:"process"`
	Parallel   bool     `json:"parallel"`
	Every      *string  `json:"every"`
	Owner      *string  `json:"owner"`
	Created    string   `json:"created"`
	Updated    string   `json:"updated"`
	Started    *string  `json:"started"`
	Completed  *string  `json:"completed"`
	LastDone   *string  `json:"last_done"`
	Depends    []string `json:"depends"`
	Parent     *string  `json:"parent"`
	Tags       []string `json:"tags"`
	Source     *string  `json:"source"`
	Model      *string  `json:"model"`
	Agent      *string  `json:"agent"`
	Spec       *string  `json:"spec"`
	Plan       *string  `json:"plan"`
	Step       *string  `json:"step"`
	Body       string   `json:"body"`
	Notes      []Note   `json:"notes"`
}

func (t Task) Prefix() string { return prefixOf(t.ID) }

type Relation struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}
type Dependency struct {
	ID       string  `json:"id"`
	Title    *string `json:"title"`
	Status   *string `json:"status"`
	Resolved bool    `json:"resolved"`
}
type ProjectsResult struct {
	Projects []Project `json:"projects"`
	Warnings []string  `json:"warnings"`
}
type PrimeResult struct {
	Prefix   string      `json:"prefix"`
	Counts   Counts      `json:"counts"`
	Ready    []Row       `json:"ready"`
	Doing    []Row       `json:"doing"`
	Parked   []ParkedRow `json:"parked"`
	Warnings []string    `json:"warnings"`
}
type TreeResult struct {
	Nodes    []TreeNode `json:"nodes"`
	Warnings []string   `json:"warnings"`
}
type TreeNode struct {
	Row      Row
	Children []TreeNode
}
type RowsResult struct {
	Tasks    []Row    `json:"tasks"`
	Warnings []string `json:"warnings"`
}
type ParkedResult struct {
	Tasks    []ParkedRow `json:"tasks"`
	Warnings []string    `json:"warnings"`
}
type ActionExplanation struct {
	Action    string           `json:"action"`
	Actor     string           `json:"actor"`
	Available bool             `json:"available"`
	Reasons   []ActionEvidence `json:"reasons"`
	Signals   []ActionEvidence `json:"signals"`
	Subject   *AnswerSubject   `json:"subject,omitempty"`
	Window    *CurateWindow    `json:"window,omitempty"`
}

type ActionEvidence struct {
	Code     string         `json:"code"`
	Evidence map[string]any `json:"evidence"`
}

type AnswerSubject struct {
	Source    string `json:"source"`
	Task      string `json:"task"`
	NoteIndex *int   `json:"note_index,omitempty"`
	Host      string `json:"host,omitempty"`
	At        string `json:"at,omitempty"`
	NextStep  string `json:"next_step,omitempty"`
}

type CurateWindow struct {
	OlderThanDays int `json:"older_than_days"`
}

type DecisionSubject struct {
	Task   *bool   `json:"task,omitempty"`
	Scope  *string `json:"scope,omitempty"`
	Repo   *string `json:"repo,omitempty"`
	Path   *string `json:"path,omitempty"`
	Commit *string `json:"commit,omitempty"`
	SHA256 *string `json:"sha256,omitempty"`
	Entry  *string `json:"entry,omitempty"`
}

type DecisionData struct {
	Kind         string  `json:"kind"`
	Origin       string  `json:"origin"`
	Text         string  `json:"text"`
	Source       *string `json:"source,omitempty"`
	ScopeVerdict *string `json:"scope_verdict,omitempty"`
}

type ResolutionData struct {
	Outcome   string  `json:"outcome"`
	Text      string  `json:"text"`
	Source    string  `json:"source"`
	SeenScope *string `json:"seen_scope,omitempty"`
}

type LogicalResolution struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	At      string          `json:"at"`
	By      string          `json:"by"`
	Subject DecisionSubject `json:"subject"`
	Data    ResolutionData  `json:"data"`
}

type OpenDependentRow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type OpenDependents struct {
	Tasks               []OpenDependentRow `json:"tasks"`
	Complete            bool               `json:"complete"`
	UnavailableProjects []string           `json:"unavailable_projects"`
	ObservedAt          string             `json:"observed_at"`
}

type LogicalDecision struct {
	ID                    string             `json:"id"`
	Type                  string             `json:"type"`
	At                    string             `json:"at"`
	By                    string             `json:"by"`
	Subject               DecisionSubject    `json:"subject"`
	Data                  DecisionData       `json:"data"`
	State                 string             `json:"state"`
	Resolution            *LogicalResolution `json:"resolution"`
	SeenScope             *string            `json:"seen_scope"`
	ScopeChangedSinceOpen *bool              `json:"scope_changed_since_open"`
	OpenDependents        OpenDependents     `json:"open_dependents"`
}

type ShowResult struct {
	Actions    []ActionExplanation `json:"actions,omitempty"`
	Decisions  []LogicalDecision   `json:"decisions,omitempty"`
	Task       Task                `json:"task"`
	SpecPath   *string             `json:"spec_path"`
	PlanPath   *string             `json:"plan_path"`
	StepFound  *bool               `json:"step_found"`
	DependsOn  []Dependency        `json:"depends_on"`
	Parent     *Relation           `json:"parent"`
	Children   []Relation          `json:"children"`
	Claim      *ClaimInfo          `json:"claim"`
	Park       *ParkInfo           `json:"park"`
	Escalation *Escalation         `json:"escalation"`
	Periodic   *Periodic           `json:"periodic"`
	Warnings   []string            `json:"warnings"`
}

func (s ShowResult) LiveClaim() *ClaimInfo { return liveClaim(s.Claim) }

type RootResult struct {
	Prefix   string   `json:"prefix"`
	Root     string   `json:"root"`
	Warnings []string `json:"warnings"`
}
type Tag struct {
	Tag      string         `json:"tag"`
	Meaning  *string        `json:"meaning"`
	Count    int            `json:"count"`
	Projects map[string]int `json:"projects"`
}
type TagsResult struct {
	Tags     []Tag    `json:"tags"`
	Warnings []string `json:"warnings"`
}
type AddResult struct {
	ID       string   `json:"id"`
	Action   string   `json:"action"`
	Warnings []string `json:"warnings"`
}
type WriteResult struct {
	ID       string   `json:"id"`
	Warnings []string `json:"warnings"`
}

type PendingTaskRef struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	LongTitle string `json:"long_title,omitempty"`
	Tldr      string `json:"tldr,omitempty"`
	Status    string `json:"status"`
	Project   string `json:"project"`
}

type PendingCoverage struct {
	Complete            bool     `json:"complete"`
	UnavailableProjects []string `json:"unavailable_projects"`
}

type PendingItem struct {
	Type       string           `json:"type"`
	Task       PendingTaskRef   `json:"task"`
	OpenedAt   *string          `json:"opened_at"`
	AgeSeconds *int64           `json:"age_seconds"`
	Decision   *LogicalDecision `json:"decision,omitempty"`
	Source     string           `json:"source,omitempty"`
	Host       *string          `json:"host,omitempty"`
	Reason     *string          `json:"reason,omitempty"`
	Text       *string          `json:"text,omitempty"`
}

type PendingResult struct {
	ObservedAt string          `json:"observed_at"`
	Coverage   PendingCoverage `json:"coverage"`
	Items      []PendingItem   `json:"items"`
	Warnings   []string        `json:"warnings"`
}

type DecisionAnswerSpec struct {
	Outcome   string // "accept", "decline", "reply"
	Text      string
	SeenScope string
}

type DecisionOut struct {
	ID         string             `json:"id"`
	Action     string             `json:"action"`
	Replayed   bool               `json:"replayed"`
	Decision   LogicalDecision    `json:"decision"`
	Resolution *LogicalResolution `json:"resolution"`
	Warnings   []string           `json:"warnings"`
}
type ListOpts struct {
	Status      []string
	SortUpdated bool
}
type ParkSpec struct {
	NextStep       string
	WaitingOnUser  bool
	Reason         string
	DecisionID     string
	DecisionKind   string
	DecisionOrigin string
	DecisionText   string
	ArtifactRepo   string
	ArtifactPath   string
	ArtifactCommit string
	ArtifactSHA256 string
}
