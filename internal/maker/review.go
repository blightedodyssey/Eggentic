package maker

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/preview"
)

// Action is what a review can lead to.
type Action string

const (
	ActionLook    Action = "look"    // Start or ask a server once, to see what it offers.
	ActionPublish Action = "publish" // Put a draft to use.
	ActionBack    Action = "back"    // Put an older version to use again.
	ActionOff     Action = "off"     // Take a tool back.
)

// Fact is one line of a review.
type Fact struct {
	Label string `json:"label"` // A key of the panel's texts.
	Text  string `json:"text"`
}

// Change is a file or an entry before and after.
type Change struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Review is all that the person sees before a yes. Only one that is ready has a
// digest, and only its digest can be approved.
type Review struct {
	Action   Action    `json:"action"`
	Key      string    `json:"key"`
	To       int       `json:"to,omitempty"`
	Ready    bool      `json:"ready"`
	Digest   string    `json:"digest,omitempty"`
	Expires  time.Time `json:"expires"`
	Facts    []Fact    `json:"facts"`
	Changes  []Change  `json:"changes"`
	Preview  string    `json:"preview"` // What the tool makes of the made-up data.
	Findings []Finding `json:"findings"`
	Cases    []Case    `json:"cases"`
}

// plan is a review with the proposal behind it and the step that follows a yes.
type plan struct {
	Review
	proposal preview.Proposal
	apply    func() error
}

const reviewTTL = 5 * time.Minute // The most that preview allows. People read.

// refusal is a reason not to go on that the person can read.
type refusal struct{ reason preview.RejectReason }

func (r refusal) Error() string {
	switch r.reason {
	case preview.ReasonUntrustedSurface:
		return "a yes only counts from the panel, so nothing was done"
	case preview.ReasonSessionLocked, preview.ReasonSessionMismatch:
		return "the screen is locked, or Hyprland can't say whether it is, so nothing was done"
	case preview.ReasonExpired:
		return "this preview is too old, so nothing was done. Look at it again"
	case preview.ReasonDigestMismatch, preview.ReasonUnknownToken, preview.ReasonReplayed:
		return "this is not the preview that is open, so nothing was done"
	}
	return "something changed since the preview, so nothing was done. Look at it again"
}

// plan works out what an action would do, from what is on the disk now. It
// changes nothing.
func (m *Maker) plan(action Action, key string, to int) (*plan, error) {
	c, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	switch action {
	case ActionLook:
		return m.planLook(c, key)
	case ActionPublish:
		saved, ok := c.Drafts[key]
		if !ok {
			return nil, errors.New("save the draft first")
		}
		return m.planUse(c, saved.Draft, 0)
	case ActionBack:
		e := c.Published[key]
		if to == 0 {
			to = e.before()
		}
		v, ok := e.version(to)
		if !ok || to == e.Now {
			return nil, errors.New("there is no other version to go back to")
		}
		return m.planUse(c, v.Draft, to)
	case ActionOff:
		return m.planOff(c, key)
	}
	return nil, fmt.Errorf("there is no action %q", action)
}

func (m *Maker) planLook(c *Catalogue, key string) (*plan, error) {
	saved, ok := c.Drafts[key]
	if !ok || saved.Draft.Kind != KindMCP {
		return nil, errors.New("save the connection first")
	}
	d := saved.Draft
	p := &plan{Review: Review{Action: ActionLook, Key: key}}
	d.MCP.Offer = nil
	for _, f := range d.checkMCP() { // Without what only the look can tell.
		if f.Field != "tools" {
			p.Findings = append(p.Findings, f)
		}
	}
	p.proposal = preview.Proposal{
		Kind: preview.KindConnectionGrant, Operation: "look_at_server",
		Target:          preview.TargetRef{Kind: "draft", ID: key, Revision: fmt.Sprint(saved.Rev)},
		ContentRevision: d.MCP.from(), ToolRevision: "none", RequiredPermission: "make.look_once",
	}
	if d.MCP.URL != "" {
		p.proposal.SideEffects = []string{"ask_address_for_its_tools"}
		p.proposal.DataLeavingDevice = preview.EgressSummary{LeavesDevice: true, Destinations: []string{d.MCP.URL}, DataCategories: []string{"a greeting and a request for its tools"}}
		p.fact("does", "Asks the server once for its tools. It calls none of them.")
		p.fact("leaves", "A greeting to "+d.MCP.URL+". No key and nothing of yours.")
	} else {
		p.proposal.SideEffects = []string{"run_once_in_closed_box"}
		p.fact("does", "Starts the program once in a closed box, asks for its tools, and calls those that only read with made-up data.")
		p.fact("leaves", "Nothing. The box has no network, none of your keys, and of your files only what is named here and what lies beside it.")
		if !stopped(p.Findings) {
			real, err := resolve(d.MCP.Program)
			if err != nil {
				return nil, err
			}
			var ignored findings
			pins, err := pin(append([]string{real}, checkArgs(&ignored, real, d.MCP.Args)...)...)
			if err != nil {
				return nil, err
			}
			p.proposal.ToolRevision = digest(pins)
			p.fact("runs", shellLine(append([]string{real}, d.MCP.Args...)))
			if _, err := boxed(real, nil, nil); err != nil {
				p.Findings = append(p.Findings, Finding{Field: "program", Text: upper(err.Error()) + ".", Stops: true})
			}
		}
	}
	p.apply = func() error {
		offer, err := saved.Draft.MCP.look(m.store.now())
		if err != nil {
			return err
		}
		saved.Draft.MCP.Offer = offer
		_, err = m.store.Save(saved.Draft, saved.Rev)
		return err
	}
	return p, nil
}

// planUse puts a draft to use, or an older version again if to isn't 0.
func (m *Maker) planUse(c *Catalogue, d Draft, to int) (*plan, error) {
	key := d.Key()
	entry := c.Published[key]
	var last *Version
	if entry != nil {
		if v, ok := entry.version(entry.Now); ok {
			last = &v
		}
	}
	p := &plan{Review: Review{Action: ActionPublish, Key: key, To: to}}
	if to != 0 {
		p.Action = ActionBack
	}
	p.Findings = d.check()
	grant, err := d.grant()
	if err != nil && !stopped(p.Findings) {
		return nil, err
	}
	at, err := m.places.outside(d, last)
	if err != nil {
		p.Findings = append(p.Findings, Finding{Field: "name", Text: upper(err.Error()) + ".", Stops: true})
	}
	gone := at.path != "" && at.text == "" // Somebody took it out. Then it can come back.
	if to == 0 && last != nil && at.ours && !gone && digest(last.Draft) == digest(d) && digest(last.Grant) == digest(grant) {
		p.Findings = append(p.Findings, Finding{Field: "name", Text: "This is in use already, just like this.", Stops: true})
	}
	// Only for a name that this tool doesn't hold yet.
	if at.path != "" && at.text == "" && (d.Kind == KindMCP || d.Kind == KindAPI) && !stopped(p.Findings) {
		p.Findings = append(p.Findings, m.clashes(d)...)
	}
	if !at.ours {
		p.Findings = append(p.Findings, Finding{Field: "name", Text: "What is there now was changed since you published it. It is moved to " + m.kept() + ", and this takes its place."})
	}
	if !stopped(p.Findings) {
		if p.Cases, p.Preview, err = d.try(c.skills()); err != nil {
			return nil, err
		}
	}
	after := m.places.want(d)
	p.Changes = d.changes(last, at, after)
	p.describe(d, m.places)
	p.proposal = preview.Proposal{
		Kind: proposalKinds[d.Kind], Operation: "use_" + string(d.Kind),
		Target:             preview.TargetRef{Kind: "published", ID: key, Revision: digest([]any{at.text, at.ours, entry})},
		ContentRevision:    digest([]any{d, after}),
		ToolRevision:       digest(grant),
		RequiredPermission: "make.publish." + string(d.Kind),
		SideEffects:        []string{"write_make_catalogue"},
		AffectedPaths:      []string{m.store.path()},
	}
	if at.path != "" {
		p.proposal.SideEffects = append(p.proposal.SideEffects, "write_"+string(d.Kind)+"_for_agents")
		p.proposal.AffectedPaths = append(p.proposal.AffectedPaths, at.path)
	}
	if grant.Address != "" {
		p.proposal.DataLeavingDevice = preview.EgressSummary{LeavesDevice: true, Destinations: []string{grant.Address}, DataCategories: []string{"what an agent fills in"}}
	}
	p.apply = func() error {
		return m.use(d, grant, to, func() error { return m.places.put(d, after, m.kept()) })
	}
	return p, nil
}

var proposalKinds = map[Kind]preview.ProposalKind{
	KindSkill: preview.KindSkill, KindMCP: preview.KindConnectionGrant, KindAPI: preview.KindConnectionGrant,
	KindView: preview.KindSettingsChange, KindCLI: preview.KindSettingsChange,
}

func (m *Maker) planOff(c *Catalogue, key string) (*plan, error) {
	entry := c.Published[key]
	last, ok := Version{}, false
	if entry != nil {
		last, ok = entry.version(entry.Now)
	}
	if !ok {
		return nil, errors.New("this is not in use")
	}
	d := last.Draft
	p := &plan{Review: Review{Action: ActionOff, Key: key}}
	at, err := m.places.placeOf(d, &last)
	switch {
	case errors.Is(err, errTaken): // Somebody else's now, so it stays.
		p.Findings = append(p.Findings, Finding{Field: "name", Text: "What is there now is not from Make. It stays as it is, and only Make forgets the tool."})
		at = target{ours: true}
	case err != nil:
		p.Findings = append(p.Findings, Finding{Field: "name", Text: upper(err.Error()) + ".", Stops: true})
	case !at.ours && at.text != "":
		p.Findings = append(p.Findings, Finding{Field: "name", Text: "What is there now was changed since you published it. It is moved to " + m.kept() + "."})
	}
	p.Changes = d.changes(&last, at, "")
	p.fact("does", "Takes it away from the agents. All versions stay here, so you can go back.")
	p.proposal = preview.Proposal{
		Kind: preview.KindSettingsChange, Operation: "take_back_" + string(d.Kind),
		Target:          preview.TargetRef{Kind: "published", ID: key, Revision: digest([]any{at.text, at.ours, entry})},
		ContentRevision: "none", ToolRevision: "none", RequiredPermission: "make.take_back",
		SideEffects: []string{"write_make_catalogue", "remove_for_agents"}, AffectedPaths: []string{m.store.path()},
	}
	p.apply = func() error {
		if at.path != "" {
			if err := m.places.take(d, m.kept()); err != nil {
				return err
			}
		}
		return m.store.Change(func(c *Catalogue) error {
			if e := c.Published[key]; e != nil {
				e.Now = 0
			}
			return nil
		})
	}
	return p, nil
}

func (m *Maker) kept() string { return filepath.Join(m.store.dir, "kept") }

// use records the version first. A tool that isn't in the catalogue does
// nothing, but one that nobody recorded could not be taken back.
func (m *Maker) use(d Draft, grant Grant, to int, put func() error) error {
	key, before := d.Key(), 0
	err := m.store.Change(func(c *Catalogue) error {
		e := c.Published[key]
		if e == nil {
			e = &Entry{}
			c.Published[key] = e
		}
		before = e.Now
		if to != 0 {
			e.Now = to
			return nil
		}
		n := 1
		if len(e.Versions) > 0 {
			n = e.Versions[len(e.Versions)-1].N + 1
		}
		e.Versions = append(e.Versions, Version{N: n, Draft: d, Grant: grant, Approved: m.store.now().UTC(), Digest: digest([]any{d, grant})})
		e.Now = n
		return nil
	})
	if err != nil {
		return err
	}
	if err := put(); err != nil {
		return errors.Join(err, m.store.Change(func(c *Catalogue) error {
			e := c.Published[key]
			if to == 0 {
				e.Versions = e.Versions[:len(e.Versions)-1]
			}
			if e.Now = before; len(e.Versions) == 0 {
				delete(c.Published, key)
			}
			return nil
		}))
	}
	return m.store.Change(func(c *Catalogue) error {
		if e := c.Published[key]; e != nil && len(e.Versions) > maxVersions {
			e.Versions = slices.Delete(e.Versions, 0, len(e.Versions)-maxVersions)
		}
		return nil
	})
}

func (p *plan) fact(label, text string) { p.Facts = append(p.Facts, Fact{label, text}) }

// check says what is wrong with a draft or worth knowing, always in the same
// order.
func (d Draft) check() []Finding {
	list := d.checkKind()
	slices.SortFunc(list, func(a, b Finding) int {
		return cmp.Or(strings.Compare(a.Field, b.Field), strings.Compare(a.Text, b.Text))
	})
	return slices.Compact(list)
}

func (d Draft) checkKind() []Finding {
	switch d.Kind {
	case KindSkill:
		return d.checkSkill()
	case KindMCP:
		return d.checkMCP()
	case KindAPI:
		return d.checkAPI()
	case KindView:
		return d.checkView()
	}
	return d.checkCLI()
}

// try runs a draft with made-up data only.
func (d Draft) try(skills []Draft) (cases []Case, shown string, err error) {
	switch d.Kind {
	case KindSkill:
		cases, err = d.testSkill(skills)
		return cases, "", err
	case KindMCP:
		return d.testMCP(), d.MCP.told(), nil
	case KindAPI:
		return d.testAPI(), d.apiTool().told() + "\n\n" + d.API.sampleRequest(), nil
	case KindView:
		cases, err = d.testView()
		return cases, d.View.asText(), err
	}
	argv, err := d.CLI.argv()
	return d.testCLI(), shellLine(argv), err
}

// asText is the view's preview in the panel, which only shows plain text.
func (v *View) asText() string {
	lines := []string{v.Title}
	for _, row := range v.Rows {
		var parts []string
		for _, f := range v.Fields {
			parts = append(parts, row[f])
		}
		lines = append(lines, strings.Join(parts, " · "))
	}
	return strings.Join(lines, "\n")
}

// grant is what a yes to this draft would allow.
func (d Draft) grant() (g Grant, err error) {
	switch d.Kind {
	case KindMCP:
		if o := d.MCP.offered(); o != nil {
			g.Pins, g.Tools, g.Address = o.Pins, d.MCP.chosen(), d.MCP.URL
		}
	case KindAPI:
		t := d.apiTool()
		g.Tools, g.Address = []PinnedTool{{t.Name, t.Sum()}}, d.API.Origin
	case KindCLI:
		g.Argv, err = d.CLI.argv()
	}
	return g, err
}

// outside looks at what publishing would change outside of the catalogue.
func (p places) outside(d Draft, last *Version) (target, error) {
	switch d.Kind {
	case KindSkill:
		if err := p.takenByApp(d.Name); err != nil {
			return target{}, err
		}
		t, err := p.placeOf(d, last)
		for _, dir := range p.linkDirs() {
			if err == nil {
				_, err = p.linkIn(dir, d.Name)
			}
		}
		return t, err
	}
	return p.placeOf(d, last)
}

// placeOf looks only at what Make itself puts somewhere for a tool.
func (p places) placeOf(d Draft, last *Version) (target, error) {
	switch {
	case d.Kind == KindSkill:
		return p.skillAt(d.Name, last)
	case (d.Kind == KindMCP || d.Kind == KindAPI) && p.hasApp():
		return p.serverAt(d.Name, last)
	}
	return target{ours: true}, nil
}

// want is what should be there afterwards.
func (p places) want(d Draft) string {
	switch d.Kind {
	case KindSkill:
		return d.renderSkill()
	case KindMCP, KindAPI:
		if p.hasApp() {
			return p.listEntry(d)
		}
	}
	return ""
}

func (p places) put(d Draft, text, kept string) error {
	switch d.Kind {
	case KindSkill:
		return p.putSkill(d.Name, text, kept)
	case KindMCP, KindAPI:
		return p.setServer(d.Name, text, kept)
	}
	return nil
}

func (p places) take(d Draft, kept string) error {
	if d.Kind == KindSkill {
		return p.dropSkill(d.Name, kept)
	}
	return p.setServer(d.Name, "", kept)
}

// changes are the texts before and after. For a tool that lives only in the
// catalogue that is the tool itself.
func (d Draft) changes(last *Version, at target, after string) []Change {
	if at.path != "" {
		return []Change{{Path: at.path, Before: at.text, After: after}}
	}
	return nil
}
