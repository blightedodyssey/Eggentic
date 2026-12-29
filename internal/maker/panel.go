package maker

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"
)

const (
	// Protocol is what the panel and this program speak over the pipe between
	// them: one JSON object in a line each way, and one answer to each request.
	Protocol = "borderline.make.v1"

	maxRequest = 256 << 10
)

// Request is one step of the panel. Fields that a step doesn't use stay empty.
type Request struct {
	Protocol string `json:"protocol"`
	ID       int    `json:"id"`
	Do       string `json:"do"`

	Key       string          `json:"key,omitempty"`
	Draft     json.RawMessage `json:"draft,omitempty"`
	Rev       int             `json:"rev,omitempty"`
	Action    Action          `json:"action,omitempty"`
	To        int             `json:"to,omitempty"`
	Digest    string          `json:"digest,omitempty"`
	File      string          `json:"file,omitempty"`
	Operation string          `json:"operation,omitempty"`
}

// Answer belongs to the request with the same ID.
type Answer struct {
	Protocol string `json:"protocol"`
	ID       int    `json:"id"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`

	List       []Item      `json:"list,omitempty"`
	Item       *Opened     `json:"item,omitempty"`
	Review     *Review     `json:"review,omitempty"`
	Conflict   *SavedDraft `json:"conflict,omitempty"`
	Operations []Operation `json:"operations,omitempty"`
	Draft      *Draft      `json:"draft,omitempty"`
}

// Item is one tool in the panel's list.
type Item struct {
	Key     string `json:"key"`
	Kind    Kind   `json:"kind"`
	Name    string `json:"name"`
	About   string `json:"about"`
	Draft   bool   `json:"draft"`   // There is one.
	Now     int    `json:"now"`     // The version in use, or 0.
	Changed string `json:"changed"` // What is not as it was published, or "".
}

// Opened is one tool with everything the panel needs to go on with it.
type Opened struct {
	Key      string     `json:"key"`
	Draft    Draft      `json:"draft"`
	Rev      int        `json:"rev"` // 0 if there is no draft and this is what is in use.
	Findings []Finding  `json:"findings"`
	Now      int        `json:"now"`
	Versions []Released `json:"versions"`
	Brief    string     `json:"brief"`
	Offer    []Offered  `json:"offer"`
}

// Released is a version to go back to.
type Released struct {
	N        int       `json:"n"`
	Approved time.Time `json:"approved"`
}

// Offered is a tool of a server to choose or not.
type Offered struct {
	Name  string `json:"name"`
	About string `json:"about"`
	Reads bool   `json:"reads"` // Only these can be chosen.
}

// Run answers the panel until it hangs up. It ends with the panel, so nothing
// is left running while nobody makes anything.
func (m *Maker) Run(in io.Reader, out io.Writer) error {
	r := bufio.NewReaderSize(in, 64<<10)
	for {
		line, err := readLine(r, maxRequest)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		b, err := json.Marshal(m.handle(line))
		if err != nil {
			return err
		}
		if _, err := out.Write(append(b, '\n')); err != nil {
			return err
		}
	}
}

func (m *Maker) handle(line []byte) Answer {
	var q Request
	a := Answer{Protocol: Protocol}
	err := strict(line, &q)
	if a.ID = q.ID; err == nil && q.Protocol != Protocol {
		err = fmt.Errorf("the panel and this program are not from the same version")
	}
	if err == nil {
		err = m.do(q, &a)
	}
	var c *Conflict
	if errors.As(err, &c) {
		a.Conflict = &c.Theirs
	}
	if a.OK = err == nil; err != nil {
		a.Error = upper(err.Error()) + "."
	}
	return a
}

func (m *Maker) do(q Request, a *Answer) (err error) {
	if q.Do != "approve" {
		m.Cancel() // Whatever else the person does, the old preview is over.
	}
	switch q.Do {
	case "list":
		a.List, err = m.list()
	case "open":
		a.Item, err = m.opened(q.Key)
	case "save":
		var d Draft
		if d, err = ParseDraft(q.Draft); err == nil {
			if d.Project != "" && (d.Kind == KindMCP || d.Kind == KindAPI) {
				if root := projectRoot(d.Project); !isHome(root) {
					d.Project = root
				}
			}
			m.addOffer(&d)
			if _, err = m.store.Save(d, q.Rev); err == nil {
				a.Item, err = m.opened(d.Key())
			}
		}
	case "drop":
		if err = m.store.Drop(q.Key); err == nil {
			a.List, err = m.list()
		}
	case "review":
		var r Review
		if r, err = m.Review(q.Action, q.Key, q.To); err == nil {
			a.Review = &r
		}
	case "approve":
		if err = m.Approve(q.Digest); err == nil {
			a.List, err = m.list()
		}
	case "cancel":
	case "view":
		err = m.OpenView(q.Key)
	case "operations":
		a.Operations, err = Operations(q.File)
	case "import":
		var d Draft
		if d, err = FromOpenAPI(q.File, q.Operation); err == nil {
			a.Draft = &d
		}
	default:
		err = errUnknown
	}
	return err
}

func (m *Maker) list() ([]Item, error) {
	c, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	items := map[string]Item{}
	for key, s := range c.Drafts {
		items[key] = Item{Key: key, Kind: s.Draft.Kind, Name: s.Draft.Name, About: oneLine(s.Draft.About, 160), Draft: true}
	}
	for key, e := range c.Published {
		v, ok := e.version(e.Now)
		if !ok && len(e.Versions) > 0 {
			v = e.Versions[len(e.Versions)-1]
		}
		it, there := items[key]
		if !there {
			it = Item{Key: key, Kind: v.Draft.Kind, Name: v.Draft.Name, About: oneLine(v.Draft.About, 160)}
		} else if digest(c.Drafts[key].Draft) == digest(v.Draft) {
			it.Draft = false // The same as the version.
		}
		if it.Now = e.Now; ok {
			it.Changed = m.changed(v)
		}
		items[key] = it
	}
	out := make([]Item, 0, len(items))
	for _, it := range items {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// changed says what of a tool in use is not as it was published.
func (m *Maker) changed(v Version) string {
	if p := changed(v.Grant.Pins); p != "" {
		return p + " was changed, so it is not started any more. Look at it again."
	}
	at, err := m.places.outside(v.Draft, &v)
	switch {
	case err != nil:
		return upper(err.Error()) + "."
	case at.path != "" && at.text == "":
		return "It is gone from " + at.path + "."
	case !at.ours:
		return "What is in " + at.path + " was changed since you published it."
	}
	return ""
}

func (m *Maker) opened(key string) (*Opened, error) {
	c, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	o := &Opened{Key: key}
	e := c.Published[key]
	if e != nil {
		o.Now = e.Now
		for _, v := range e.Versions {
			o.Versions = append(o.Versions, Released{v.N, v.Approved})
		}
	}
	if s, ok := c.Drafts[key]; ok {
		o.Draft, o.Rev = s.Draft, s.Rev
	} else if e != nil && len(e.Versions) > 0 {
		v, ok := e.version(e.Now)
		if !ok {
			v = e.Versions[len(e.Versions)-1]
		}
		o.Draft = v.Draft
	} else {
		return nil, errors.New("there is no such tool")
	}
	o.Findings = o.Draft.check()
	o.Brief = m.places.brief(o.Draft, o.Now > 0)
	if o.Draft.Kind == KindMCP {
		if offer := o.Draft.MCP.offered(); offer != nil {
			for _, t := range offer.Tools {
				o.Offer = append(o.Offer, Offered{t.Name, oneLine(t.Description, 300), t.OnlyReads()})
			}
		}
		o.Draft.MCP.Offer = nil
	}
	return o, nil
}

// addOffer gives a draft from the panel what its server offered. The panel only
// gets the names, and what it sends as an offer itself doesn't count.
func (m *Maker) addOffer(d *Draft) {
	if d.Kind != KindMCP {
		return
	}
	d.MCP.Offer = nil
	c, err := m.store.Load()
	if err != nil {
		return
	}
	known := []Draft{c.Drafts[d.Key()].Draft}
	if e := c.Published[d.Key()]; e != nil {
		for _, v := range e.Versions {
			known = append(known, v.Draft)
		}
	}
	for _, k := range known {
		if k.MCP != nil && k.MCP.Offer != nil && k.MCP.Offer.From == d.MCP.from() {
			d.MCP.Offer = k.MCP.Offer
			return
		}
	}
}
