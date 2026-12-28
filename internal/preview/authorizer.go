package preview

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

const (
	DefaultGrantTTL = 30 * time.Second
	MaxGrantTTL     = 2 * time.Minute
)

// RejectReason classifies why an approval or consumption attempt was denied.
type RejectReason string

const (
	ReasonAllowed             RejectReason = "allowed"
	ReasonUntrustedSurface    RejectReason = "untrusted_surface"
	ReasonSessionLocked       RejectReason = "session_locked"
	ReasonSessionMismatch     RejectReason = "session_mismatch"
	ReasonExpired             RejectReason = "expired"
	ReasonDigestMismatch      RejectReason = "digest_mismatch"
	ReasonUnknownToken        RejectReason = "unknown_token"
	ReasonReplayed            RejectReason = "replayed"
	ReasonRevoked             RejectReason = "revoked"
	ReasonTargetChanged       RejectReason = "target_changed"
	ReasonSourceChanged       RejectReason = "source_changed"
	ReasonRevisionChanged     RejectReason = "revision_changed"
	ReasonUnapprovedSideEffect RejectReason = "unapproved_side_effect"
	ReasonUnapprovedEgress    RejectReason = "unapproved_egress"
	ReasonNativeAuthRequired  RejectReason = "native_auth_required"
	ReasonUncertainRetry      RejectReason = "uncertain_retry_requires_source_query"
)

// SessionState describes the live desktop session state checked at approval and use.
type SessionState struct {
	SessionID string `json:"session_id"`
	Unlocked  bool   `json:"unlocked"`
}

// ApprovalRequest represents a human decision attempt from a review surface.
type ApprovalRequest struct {
	Surface        ReviewSurface
	Session        SessionState
	Proposal       ResolvedProposal
	ExpectedDigest string
	GrantTTL       time.Duration
}

// ConsentGrant is a short-lived, one-shot authorization token bound to a single
// resolved proposal, target, revision, and active unlocked session.
type ConsentGrant struct {
	Token              string         `json:"token"`
	ProposalDigest     string         `json:"proposal_digest"`
	ProjectID          string         `json:"project_id"`
	Target             TargetRef      `json:"target"`
	Source             ProposalSource `json:"source"`
	ContentRevision    string         `json:"content_revision"`
	ToolRevision       string         `json:"tool_revision"`
	ApprovedSideEffects []string      `json:"approved_side_effects,omitempty"`
	ApprovedEgress     EgressSummary  `json:"approved_egress"`
	NativeAuthRequired bool           `json:"native_auth_required,omitempty"`
	SessionID          string         `json:"session_id"`
	IssuedAt           time.Time      `json:"issued_at"`
	ExpiresAt          time.Time      `json:"expires_at"`
}

// ExecutionCheck carries the live state rechecked immediately before executing
// an authorized operation.
type ExecutionCheck struct {
	Token                     string
	Session                   SessionState
	CurrentTarget             TargetRef
	CurrentSource             ProposalSource
	CurrentContentRevision    string
	CurrentToolRevision       string
	RequestedSideEffects      []string
	RequestedEgress           EgressSummary
	NativeAuthSatisfiedByUser bool
	AutoAnsweredNativeAuth    bool
	IsRetryAfterUncertain     bool
	SourceQueriedBeforeRetry  bool
}

// Decision is the result of Approve or Consume.
type Decision struct {
	Allowed bool         `json:"allowed"`
	Reason  RejectReason `json:"reason"`
	Detail  string       `json:"detail,omitempty"`
}

type storedGrant struct {
	grant     ConsentGrant
	consumed  bool
	revoked   bool
	uncertain bool
}

// Authorizer manages one-shot consent grants with strict recheck-at-use.
type Authorizer struct {
	mu     sync.Mutex
	nowFn  func() time.Time
	grants map[string]*storedGrant
}

// NewAuthorizer returns an Authorizer using time.Now when nowFn is nil.
func NewAuthorizer(nowFn func() time.Time) *Authorizer {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Authorizer{
		nowFn:  nowFn,
		grants: make(map[string]*storedGrant),
	}
}

// Approve validates that consent comes only from SurfaceTrustedReview in an
// active unlocked session for an unexpired proposal, and issues a one-shot grant.
func (a *Authorizer) Approve(req ApprovalRequest) (ConsentGrant, Decision) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if req.Surface != SurfaceTrustedReview {
		return ConsentGrant{}, Decision{
			Allowed: false,
			Reason:  ReasonUntrustedSurface,
			Detail:  fmt.Sprintf("surface %q cannot authorize consequential operations", req.Surface),
		}
	}
	if !req.Session.Unlocked || req.Session.SessionID == "" {
		return ConsentGrant{}, Decision{
			Allowed: false,
			Reason:  ReasonSessionLocked,
			Detail:  "active unlocked session is required to grant consent",
		}
	}
	now := a.nowFn().UTC()
	if !now.Before(req.Proposal.ExpiresAt) {
		return ConsentGrant{}, Decision{
			Allowed: false,
			Reason:  ReasonExpired,
			Detail:  "proposal expired before approval",
		}
	}
	if req.ExpectedDigest != "" && req.ExpectedDigest != req.Proposal.Digest {
		return ConsentGrant{}, Decision{
			Allowed: false,
			Reason:  ReasonDigestMismatch,
			Detail:  "proposal digest does not match reviewed preview",
		}
	}

	ttl := req.GrantTTL
	if ttl <= 0 {
		ttl = DefaultGrantTTL
	}
	if ttl > MaxGrantTTL {
		ttl = MaxGrantTTL
	}
	expiresAt := now.Add(ttl)
	if req.Proposal.ExpiresAt.Before(expiresAt) {
		expiresAt = req.Proposal.ExpiresAt
	}

	token, err := randomToken()
	if err != nil {
		return ConsentGrant{}, Decision{
			Allowed: false,
			Reason:  ReasonUnknownToken,
			Detail:  fmt.Sprintf("token generation failed: %v", err),
		}
	}

	grant := ConsentGrant{
		Token:               token,
		ProposalDigest:      req.Proposal.Digest,
		ProjectID:           req.Proposal.Proposal.ProjectID,
		Target:              req.Proposal.Proposal.Target,
		Source:              req.Proposal.Proposal.Source,
		ContentRevision:     req.Proposal.Proposal.ContentRevision,
		ToolRevision:        req.Proposal.Proposal.ToolRevision,
		ApprovedSideEffects: append([]string(nil), req.Proposal.Proposal.SideEffects...),
		ApprovedEgress: EgressSummary{
			LeavesDevice:   req.Proposal.Proposal.DataLeavingDevice.LeavesDevice,
			Destinations:   append([]string(nil), req.Proposal.Proposal.DataLeavingDevice.Destinations...),
			DataCategories: append([]string(nil), req.Proposal.Proposal.DataLeavingDevice.DataCategories...),
		},
		NativeAuthRequired: req.Proposal.Proposal.NativeAuthRequired,
		SessionID:          req.Session.SessionID,
		IssuedAt:           now,
		ExpiresAt:          expiresAt,
	}
	a.grants[token] = &storedGrant{grant: grant}
	return grant, Decision{Allowed: true, Reason: ReasonAllowed}
}

// Consume atomically rechecks session, expiry, revocation, target, source,
// revisions, side effects, egress, and native auth, consuming the token once.
func (a *Authorizer) Consume(chk ExecutionCheck) Decision {
	a.mu.Lock()
	defer a.mu.Unlock()

	rec := a.findGrantLocked(chk.Token)
	if rec == nil {
		return Decision{Allowed: false, Reason: ReasonUnknownToken, Detail: "consent token not found"}
	}
	if rec.consumed {
		return Decision{Allowed: false, Reason: ReasonReplayed, Detail: "consent token already consumed"}
	}
	if rec.revoked {
		return Decision{Allowed: false, Reason: ReasonRevoked, Detail: "consent grant was revoked"}
	}
	if !chk.Session.Unlocked {
		rec.revoked = true
		return Decision{Allowed: false, Reason: ReasonSessionLocked, Detail: "session locked; grant cancelled"}
	}
	if chk.Session.SessionID != rec.grant.SessionID {
		return Decision{Allowed: false, Reason: ReasonSessionMismatch, Detail: "session ID does not match grant"}
	}
	now := a.nowFn().UTC()
	if !now.Before(rec.grant.ExpiresAt) {
		return Decision{Allowed: false, Reason: ReasonExpired, Detail: "consent grant expired"}
	}
	if chk.CurrentTarget != rec.grant.Target {
		return Decision{Allowed: false, Reason: ReasonTargetChanged, Detail: "target or window changed since preview"}
	}
	if chk.CurrentSource != rec.grant.Source {
		return Decision{Allowed: false, Reason: ReasonSourceChanged, Detail: "proposal source changed since preview"}
	}
	if chk.CurrentContentRevision != rec.grant.ContentRevision || chk.CurrentToolRevision != rec.grant.ToolRevision {
		return Decision{Allowed: false, Reason: ReasonRevisionChanged, Detail: "content or tool revision changed since preview"}
	}
	if !isSubset(chk.RequestedSideEffects, rec.grant.ApprovedSideEffects) {
		return Decision{Allowed: false, Reason: ReasonUnapprovedSideEffect, Detail: "requested side effect was not approved"}
	}
	if !egressAllowed(chk.RequestedEgress, rec.grant.ApprovedEgress) {
		return Decision{Allowed: false, Reason: ReasonUnapprovedEgress, Detail: "requested network destination was not approved"}
	}
	if rec.grant.NativeAuthRequired && (!chk.NativeAuthSatisfiedByUser || chk.AutoAnsweredNativeAuth) {
		return Decision{Allowed: false, Reason: ReasonNativeAuthRequired, Detail: "native authentication must be completed directly by the user"}
	}
	if chk.IsRetryAfterUncertain && !chk.SourceQueriedBeforeRetry {
		return Decision{Allowed: false, Reason: ReasonUncertainRetry, Detail: "must query source before retrying an uncertain result"}
	}

	rec.consumed = true
	return Decision{Allowed: true, Reason: ReasonAllowed}
}

// Revoke cancels a single grant before use.
func (a *Authorizer) Revoke(token string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	rec := a.findGrantLocked(token)
	if rec == nil || rec.consumed || rec.revoked {
		return false
	}
	rec.revoked = true
	return true
}

// RevokeSession cancels all unconsumed grants issued for sessionID (e.g. on lock).
func (a *Authorizer) RevokeSession(sessionID string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, rec := range a.grants {
		if rec.grant.SessionID == sessionID && !rec.consumed && !rec.revoked {
			rec.revoked = true
			n++
		}
	}
	return n
}

func (a *Authorizer) findGrantLocked(token string) *storedGrant {
	if token == "" {
		return nil
	}
	rec, ok := a.grants[token]
	if !ok {
		return nil
	}
	if subtle.ConstantTimeCompare([]byte(rec.grant.Token), []byte(token)) != 1 {
		return nil
	}
	return rec
}

func randomToken() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func isSubset(requested, approved []string) bool {
	if len(requested) == 0 {
		return true
	}
	allow := make(map[string]struct{}, len(approved))
	for _, s := range approved {
		allow[s] = struct{}{}
	}
	for _, r := range requested {
		if _, ok := allow[r]; !ok {
			return false
		}
	}
	return true
}

func egressAllowed(requested, approved EgressSummary) bool {
	if !requested.LeavesDevice {
		return len(requested.Destinations) == 0
	}
	if !approved.LeavesDevice {
		return false
	}
	return isSubset(requested.Destinations, approved.Destinations)
}
