package queue

// AgentState keeps observed lifecycle states strictly distinct.
// A "blocked" agent is NOT automatically an approval request, and "done" does
// not prove a test suite passed.
type AgentState string

const (
	StateIdle    AgentState = "idle"
	StateWorking AgentState = "working"
	StateBlocked AgentState = "blocked"
	StateDone    AgentState = "done"
	StateUnknown AgentState = "unknown"
)

// TargetIdentity binds a review item to a specific runtime target rather than
// a reusable label or bare pane ID.
type TargetIdentity struct {
	MachineID  string `json:"machine_id"`
	ProjectID  string `json:"project_id"`
	SessionID  string `json:"session_id"`
	PaneID     string `json:"pane_id"`
	ProcessGen uint64 `json:"process_gen"`
	EventRev   uint64 `json:"event_rev"`
	AgentName  string `json:"agent_name"`
	AppID      string `json:"app_id,omitempty"`
}

// ReviewItem represents one observed item in the focus queue.
type ReviewItem struct {
	ID                        string         `json:"id"`
	Target                    TargetIdentity `json:"target"`
	State                     AgentState     `json:"state"`
	Summary                   string         `json:"summary"`
	Source                    string         `json:"source"`
	TrustedStructuredApproval bool           `json:"trusted_structured_approval"`
	Stale                     bool           `json:"stale"`
	Epoch                     uint64         `json:"epoch"`
}

// EventKind categorizes inbound Herdr/compositor lifecycle signals.
type EventKind string

const (
	EventStatusChanged EventKind = "pane.agent_status_changed"
	EventDisconnect    EventKind = "connection.disconnected"
)

// Event is an inbound notification fed through the reducer.
// Per the contract, a status-changed event may carry only PaneID and require a
// live pane re-read before the reducer labels the item.
type Event struct {
	Kind                      EventKind  `json:"kind"`
	Epoch                     uint64     `json:"epoch"`
	PaneID                    string     `json:"pane_id"`
	ProcessGen                uint64     `json:"process_gen,omitempty"`
	EventRev                  uint64     `json:"event_rev"`
	State                     AgentState `json:"state,omitempty"`
	Summary                   string     `json:"summary,omitempty"`
	Source                    string     `json:"source,omitempty"`
	TrustedStructuredApproval bool       `json:"trusted_structured_approval,omitempty"`
	// Thin indicates the wire event carried only PaneID and must be re-read.
	Thin bool `json:"thin,omitempty"`
}

// CompositorWindow mirrors the subset of Hyprland window fields needed to pair
// a terminal client with a Herdr session at runtime.
type CompositorWindow struct {
	WindowID string `json:"window_id"`
	AppID    string `json:"app_id"`
	Title    string `json:"title"`
	ClientID string `json:"client_id,omitempty"`
	Workspace string `json:"workspace,omitempty"`
	StableID string `json:"stable_id,omitempty"` // unlike WindowID never given to a later window; not every compositor has one
}

// HerdrClient represents one client attached to a Herdr session.
type HerdrClient struct {
	ClientID string `json:"client_id"`
	WindowID string `json:"window_id,omitempty"`
	AppID    string `json:"app_id,omitempty"`
}

// HerdrPane is the live snapshot of one Herdr pane.
type HerdrPane struct {
	Target                    TargetIdentity `json:"target"`
	State                     AgentState     `json:"state"`
	Summary                   string         `json:"summary"`
	Source                    string         `json:"source"`
	TrustedStructuredApproval bool           `json:"trusted_structured_approval"`
	Detached                  bool           `json:"detached"`
	// Busy means that its window would refuse to go there now, because the
	// person is typing in it or it has a question of its own open.
	Busy                      bool           `json:"busy,omitempty"`
	AttachedClients           []HerdrClient  `json:"attached_clients"`
}

// Snapshot is a filtered inventory taken from Herdr before/after subscribing.
type Snapshot struct {
	Epoch uint64      `json:"epoch"`
	Panes []HerdrPane `json:"panes"`
}

// DecisionKind classifies the exact outcome of Select or Back.
type DecisionKind string

const (
	DecisionFocused       DecisionKind = "focused"
	DecisionReturned      DecisionKind = "returned"
	DecisionChoose        DecisionKind = "choose"
	DecisionRefresh       DecisionKind = "refresh"
	DecisionStale         DecisionKind = "stale"
	DecisionDetached      DecisionKind = "detached"
	DecisionUnavailable   DecisionKind = "unavailable"
	DecisionBusy          DecisionKind = "busy"
	DecisionRejected      DecisionKind = "rejected"
	DecisionVerifyFailed  DecisionKind = "verify_failed"
	DecisionNoPrior       DecisionKind = "no_prior"
	DecisionPriorClosed   DecisionKind = "prior_closed"
)

// Candidate identifies one disambiguation option when a target is ambiguous.
type Candidate struct {
	ItemID    string `json:"item_id,omitempty"`
	ProjectID string `json:"project_id,omitempty"`
	AgentName string `json:"agent_name,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	ClientID  string `json:"client_id,omitempty"`
	WindowID  string `json:"window_id,omitempty"`
	PaneID    string `json:"pane_id,omitempty"`
}

// SelectRequest represents an explicit user selection from the queue or command.
type SelectRequest struct {
	// Deliberate must be true; background events never steal focus.
	Deliberate bool `json:"deliberate"`
	// ItemID selects one exact review item. If empty, ProjectID+AgentName is queried.
	ItemID    string `json:"item_id,omitempty"`
	ProjectID string `json:"project_id,omitempty"`
	AgentName string `json:"agent_name,omitempty"`
	// Expected optionally pins the identity the caller observed (e.g. to detect stale replay).
	Expected *TargetIdentity `json:"expected,omitempty"`
	// ClientID optionally resolves a multi-client chooser selection.
	ClientID string `json:"client_id,omitempty"`
	// Guard flags: focus requests may never launch, approve, or submit prompts.
	RequestedLaunch  bool `json:"requested_launch,omitempty"`
	RequestedApprove bool `json:"requested_approve,omitempty"`
	RequestedSubmit  bool `json:"requested_submit,omitempty"`
}

// FocusOutcome records expected vs. observed focus facts for pilot verification.
type FocusOutcome struct {
	Decision       DecisionKind `json:"decision"`
	Reason         string       `json:"reason"`
	ClientID       string       `json:"client_id,omitempty"`
	WindowID       string       `json:"window_id,omitempty"`
	PaneID         string       `json:"pane_id,omitempty"`
	ProcessGen     uint64       `json:"process_gen,omitempty"`
	PriorWindowID  string       `json:"prior_window_id,omitempty"`
	FocusChanged   bool         `json:"focus_changed"`
	Verified       bool         `json:"verified"`
	Candidates     []Candidate  `json:"candidates,omitempty"`
	ObservedState  AgentState   `json:"observed_state,omitempty"`
	IsApproval     bool         `json:"is_approval"`
}

// PriorFocus tracks the window the user left independently from the review queue
// so Back can never reopen a closed window.
type PriorFocus struct {
	WindowID string `json:"window_id"`
	AppID    string `json:"app_id,omitempty"`
	StableID string `json:"stable_id,omitempty"`
	Valid    bool   `json:"valid"`
}
