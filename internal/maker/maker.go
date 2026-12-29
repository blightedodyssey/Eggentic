package maker

import (
	"errors"
	"os"

	"github.com/blightedodyssey/Eggentic/internal/cmdexec"
	"github.com/blightedodyssey/Eggentic/internal/preview"
)

// Maker holds the review that is open. There is never more than one, so a yes
// can't be for another one than the person sees.
type Maker struct {
	store   *Store
	places  places
	auth    *preview.Authorizer
	surface preview.ReviewSurface
	session func() preview.SessionState

	open     *plan
	resolved preview.ResolvedProposal
	said     answered // What the agents said about a name.
}

// New is a Maker for whoever started this program.
func New(dir string) (*Maker, error) {
	s, err := Open(dir)
	if err != nil {
		return nil, err
	}
	p, err := defaultPlaces()
	if err != nil {
		return nil, err
	}
	return &Maker{
		store: s, places: p, auth: preview.NewAuthorizer(nil), surface: surface(os.Getppid()),
		session: func() preview.SessionState { return session(cmdexec.ExecRunner{}) },
	}, nil
}

// Review works out what an action would do and opens it for a yes, if nothing
// speaks against it.
func (m *Maker) Review(action Action, key string, to int) (Review, error) {
	m.open = nil
	p, err := m.plan(action, key, to)
	if err != nil {
		return Review{}, err
	}
	p.Ready = !stopped(p.Findings)
	for _, c := range p.Cases {
		p.Ready = p.Ready && c.Pass
	}
	if !p.Ready { // What it would do means nothing yet.
		p.Facts, p.Changes = nil, nil
		return p.Review, nil
	}
	r, err := m.resolve(p)
	if err != nil {
		return Review{}, err
	}
	p.Digest, p.Expires = r.Digest, r.ExpiresAt
	m.open, m.resolved = p, r
	return p.Review, nil
}

// resolve gives a plan's proposal its digest. The source holds all that the
// person sees, so the digest covers it too.
func (m *Maker) resolve(p *plan) (preview.ResolvedProposal, error) {
	q := p.proposal
	q.Source = preview.ProposalSource{Kind: preview.SourceLocalProcess, Origin: "make", ContentDigest: digest([]any{
		p.Action, p.Key, p.To, p.Facts, p.Changes, p.Preview, p.Findings, p.Cases,
	})}
	q.ProjectID, q.Summary, q.TTLSeconds = "make", string(p.Action)+" "+p.Key, int(reviewTTL.Seconds())
	return preview.Resolve(q, m.store.now())
}

// Approve takes the yes for the review that is open. Everything is worked out
// anew, and if anything is not what was on show, nothing happens. A yes counts
// once, whatever becomes of it.
func (m *Maker) Approve(digest string) error {
	p := m.open
	m.open = nil
	if p == nil || digest == "" {
		return refusal{preview.ReasonUnknownToken}
	}
	grant, dec := m.auth.Approve(preview.ApprovalRequest{
		Surface: m.surface, Session: m.session(), Proposal: m.resolved, ExpectedDigest: digest,
	})
	if !dec.Allowed {
		return refusal{dec.Reason}
	}
	fresh, err := m.plan(p.Action, p.Key, p.To)
	if err != nil {
		return err
	}
	now, err := m.resolve(fresh)
	if err != nil {
		return err
	}
	q := now.Proposal
	dec = m.auth.Consume(preview.ExecutionCheck{
		Token: grant.Token, Session: m.session(),
		CurrentTarget: q.Target, CurrentSource: q.Source,
		CurrentContentRevision: q.ContentRevision, CurrentToolRevision: q.ToolRevision,
		RequestedSideEffects: q.SideEffects, RequestedEgress: q.DataLeavingDevice,
	})
	if !dec.Allowed {
		return refusal{dec.Reason}
	}
	return fresh.apply()
}

// Cancel closes the review that is open.
func (m *Maker) Cancel() { m.open = nil }

var errUnknown = errors.New("this request is not known")
