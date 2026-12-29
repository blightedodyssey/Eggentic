// Package maker builds small tools from what the person fills in on the panel:
// a skill, an MCP connection, an API action, an HTML view or a CLI profile. Each
// is a draft that is checked, tried with made-up data and shown before a yes
// publishes it on this computer. Every published version is kept, so the one
// before can come back.
//
// A yes is a preview.ConsentGrant, bound to exactly what was on show. It only
// comes from the panel that started this program (see panel.go), never through
// the service's socket.
package maker

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Kind is one of the five builders.
type Kind string

const (
	KindSkill Kind = "skill"
	KindMCP   Kind = "mcp"
	KindAPI   Kind = "api"
	KindView  Kind = "view"
	KindCLI   Kind = "cli"
)

// Kinds are the builders in the order of the panel.
var Kinds = []Kind{KindSkill, KindMCP, KindAPI, KindView, KindCLI}

// Draft is what the person filled in. Exactly the part of its kind is set.
type Draft struct {
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
	// About says in a sentence what the tool is for. Agents see it.
	About string `json:"about"`
	// Project is the full path of the project the tool belongs to, or "" for
	// all of them. A CLI profile needs one.
	Project string `json:"project,omitempty"`

	Skill *Skill `json:"skill,omitempty"`
	MCP   *MCP   `json:"mcp,omitempty"`
	API   *API   `json:"api,omitempty"`
	View  *View  `json:"view,omitempty"`
	CLI   *CLI   `json:"cli,omitempty"`
}

// Key names a tool in the catalogue. A name is only taken within its kind.
func (d Draft) Key() string { return string(d.Kind) + "/" + d.Name }

var nameOK = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// The shared list of MCP servers allows 31, and Claude Code keeps some names.
const maxName = 31

var takenNames = map[string]bool{
	"claude-code-remote": true, "claude-device": true, "claude-in-chrome": true,
	"computer-use": true, "ide": true, "remote-devices": true, "workspace": true,
}

// ParseDraft reads one draft and refuses fields it doesn't know.
func ParseDraft(raw []byte) (Draft, error) {
	var d Draft
	if err := strict(raw, &d); err != nil {
		return Draft{}, fmt.Errorf("this draft can't be read: %w", err)
	}
	return d, d.shape()
}

// shape makes sure that a draft can be handled at all. What the person can
// put right is a Finding instead.
func (d Draft) shape() error {
	parts := map[Kind]bool{
		KindSkill: d.Skill != nil, KindMCP: d.MCP != nil, KindAPI: d.API != nil,
		KindView: d.View != nil, KindCLI: d.CLI != nil,
	}
	has, known := parts[d.Kind]
	if !known {
		return fmt.Errorf("there is no builder %q", d.Kind)
	}
	n := 0
	for _, set := range parts {
		if set {
			n++
		}
	}
	if !has || n != 1 {
		return fmt.Errorf("a draft of the kind %s holds exactly its own part", d.Kind)
	}
	if !nameOK.MatchString(d.Name) || len(d.Name) > maxName {
		return fmt.Errorf("a name is up to %d small letters, digits and single dashes, such as review-queue", maxName)
	}
	return nil
}

// Hash changes with every change to the draft.
func (d Draft) Hash() string { return digest(d) }

// Finding is something about a draft that the person should know. One that
// stops keeps the draft from being published.
type Finding struct {
	Field string `json:"field"`
	Text  string `json:"text"`
	Stops bool   `json:"stops"`
}

type findings []Finding

func (f *findings) stop(field, format string, args ...any) {
	*f = append(*f, Finding{Field: field, Text: fmt.Sprintf(format, args...), Stops: true})
}

func (f *findings) note(field, format string, args ...any) {
	*f = append(*f, Finding{Field: field, Text: fmt.Sprintf(format, args...)})
}

func stopped(list []Finding) bool {
	for _, f := range list {
		if f.Stops {
			return true
		}
	}
	return false
}

// text checks one thing the person typed or pasted: that it all shows, that it
// isn't too long, and that no key is in it.
func (f *findings) text(field, value string, limit int, lines bool) {
	if hidden := hiddenIn(value, lines); hidden != "" {
		f.stop(field, "This holds a character that doesn't show (%s). Type it again without it.", hidden)
	}
	if n := len([]rune(value)); n > limit {
		f.stop(field, "This has %d characters. The limit is %d.", n, limit)
	}
	if looksLikeKey(value) {
		f.stop(field, "This looks like a password or key. Keep it out of here and give only the name of the variable that holds it.")
	}
}

// project checks the folder the tool belongs to.
func (d Draft) project(f *findings, needed bool) {
	switch fi, err := os.Stat(d.Project); {
	case d.Project == "" && needed:
		f.stop("project", "Choose the project folder.")
	case d.Project == "":
	case !filepath.IsAbs(d.Project) || filepath.Clean(d.Project) != d.Project:
		f.stop("project", "Give the full path of the project folder.")
	case hiddenIn(d.Project, false) != "":
		f.stop("project", "The path holds a character that doesn't show.")
	case err != nil:
		f.stop("project", "There is no folder %s.", d.Project)
	case !fi.IsDir():
		f.stop("project", "%s is not a folder.", d.Project)
	}
}

// strict decodes exactly one JSON value without unknown fields.
func strict(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("there is something after its end")
	}
	return nil
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

// digest is the hash of a value as JSON. Go writes the keys of a map in order,
// so equal values have equal digests.
func digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil { // Only for types that no draft holds.
		panic(err)
	}
	return sum(b)
}

// clean is a list without empty entries and spaces around the others.
func clean(list []string) []string {
	var out []string
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
