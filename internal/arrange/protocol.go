// Package arrange lets the panel in the bar move, pin and restore windows.
//
// It has a socket of its own, so that the one for the agents stays read-only.
// A message on it is never more than a proposal: the service answers with a
// preview, and only when the panel that is open on the unlocked screen asks for
// exactly that preview, and the windows are still the same, does it act. Once.
// Nothing here can close a window, start a program, type or approve anything.
package arrange

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
)

// ProtocolVersion is shared with ArrangeModel.js in the plugin.
const ProtocolVersion = "borderline.arrange.v1"

// Requests.
const (
	kindHello   = "hello"
	kindLook    = "look"    // Show a space, and tell me when it changes.
	kindPropose = "propose" // What would this change do?
	kindApply   = "apply"   // Do what that preview says.
	kindDrop    = "drop"    // Forget the preview.
	kindSave    = "save"    // Remember this space as it is.
)

// Answers.
const (
	kindHelloAck = "hello_ack"
	kindScene    = "scene"
	kindPreview  = "preview"
	kindResult   = "result"
	kindError    = "error"
)

// Changes beyond those of workspace.ChangeKind.
const (
	changeRestore = "restore"
	changeUndo    = "undo"
	changeSave    = "save"
	changeLook    = "look" // Only in a result: the space could not be shown.
)

// request is every inbound frame. Unknown fields are rejected.
type request struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	Space    int    `json:"space,omitempty"`
	Change   string `json:"change,omitempty"`
	Window   string `json:"window,omitempty"`
	Other    string `json:"other,omitempty"`
	Place    *place `json:"place,omitempty"`
	Layout   string `json:"layout,omitempty"`
	Proposal string `json:"proposal,omitempty"`
}

// place is a part of the work area, from 0 to 1.
type place struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type helloFrame struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
}

type errorFrame struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	Error    string `json:"error"`
}

// sceneFrame is one space as it is now.
type sceneFrame struct {
	Protocol string        `json:"protocol"`
	Kind     string        `json:"kind"`
	Space    int           `json:"space"`
	Shown    int           `json:"shown"`  // The space the person is on.
	Layout   string        `json:"layout"` // tiling, freeform or scrolling
	Width    int           `json:"width"`  // Work area, for the proportions.
	Height   int           `json:"height"`
	Spaces   []int         `json:"spaces"`
	Windows  []sceneWindow `json:"windows"`
	Saved    []savedLayout `json:"saved"`
	Undo     bool          `json:"undo"`
}

type sceneWindow struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Place      place  `json:"place"`
	Floating   bool   `json:"floating"`
	Pinned     bool   `json:"pinned"`
	Fullscreen bool   `json:"fullscreen"`
	Grouped    bool   `json:"grouped"`
}

type savedLayout struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Space   int    `json:"space"`
	Windows int    `json:"windows"`
	SavedAt int64  `json:"saved_at"` // Unix seconds.
	Before  bool   `json:"before"`   // The one that the last save replaced.
}

// previewFrame says what applying it would do.
type previewFrame struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	Proposal string `json:"proposal"`
	Seconds  int    `json:"seconds"` // Good for this long.
	Change   string `json:"change"`
	Window   string `json:"window"`
	Other    string `json:"other"`
	Space    int    `json:"space"`
	Layout   string `json:"layout"` // Of the space, when that changes too.
	// Where windows will be on the space that is shown, as far as it is known.
	After   []afterWindow `json:"after"`
	Leaving []string      `json:"leaving"` // IDs that go to another space.

	Missing    []string  `json:"missing"`     // Not open. Never opened for you.
	Several    []string  `json:"several"`     // Open elsewhere, more than one.
	Brings     []fetched `json:"brings"`      // Comes from another space.
	Stays      []string  `json:"stays"`       // On the space, but not in the layout.
	Twins      []string  `json:"twins"`       // Can't be told apart any more.
	ByHand     []string  `json:"by_hand"`     // Moved by hand, so undo leaves them.
	Closed     int       `json:"closed"`      // Can't be put back.
	ScreenGone bool      `json:"screen_gone"` // Saved on a screen that isn't there.
	WaitFor    int       `json:"wait_for"`    // Seconds for windows that open late.
}

type afterWindow struct {
	ID       string `json:"id"`
	Place    place  `json:"place"`
	Floating bool   `json:"floating"`
	Pinned   bool   `json:"pinned"`
}

type fetched struct {
	Name  string `json:"name"`
	Space int    `json:"space"`
}

// Outcomes of a result.
const (
	outcomeDone    = "done"
	outcomeLate    = "late" // A window that was missing came, and got its place.
	outcomeRefused = "refused"
	outcomeFailed  = "failed" // Started, but the windows don't show it all.
)

type resultFrame struct {
	Protocol string   `json:"protocol"`
	Kind     string   `json:"kind"`
	Outcome  string   `json:"outcome"`
	Reason   string   `json:"reason"` // For refused, one of the reasons below.
	Change   string   `json:"change"`
	Window   string   `json:"window"`
	Space    int      `json:"space"`
	Missing  []string `json:"missing"`
}

// Reasons for a refusal. The panel has a sentence for each.
const (
	reasonLocked     = "locked"
	reasonNoPanel    = "no_panel"
	reasonNoDesktop  = "no_desktop"
	reasonClosed     = "closed"
	reasonReplaced   = "replaced"
	reasonChanged    = "changed"
	reasonExpired    = "expired"
	reasonUsed       = "used"
	reasonUnknown    = "unknown"
	reasonFullscreen = "fullscreen"
	reasonGrouped    = "grouped"
	reasonPinned     = "pinned"
	reasonNotTiled   = "not_tiled"
	reasonScrolling  = "scrolling"
	reasonAlready    = "already"
	reasonEmpty      = "empty"     // Nothing here to save.
	reasonNoneOpen   = "none_open" // No window of the layout is open.
	reasonNoLayout   = "no_layout"
	reasonNoUndo     = "no_undo"
	reasonDisk       = "disk"
	reasonLayout     = "layout"
)

// refusal is an error the person gets to read, by its reason.
type refusal struct{ reason string }

func (r refusal) Error() string { return "refused: " + r.reason }

func refuse(reason string) error { return refusal{reason} }

// parseRequest strictly decodes one inbound frame.
func parseRequest(raw []byte) (request, error) {
	var r request
	if len(raw) > ipc.MaxFrameBytes {
		return r, ipc.ErrFrameTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return request{}, fmt.Errorf("invalid frame: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return request{}, errors.New("invalid frame: trailing data")
	}
	if r.Protocol != ProtocolVersion {
		return request{}, fmt.Errorf("protocol mismatch: got %.40q, want %q", r.Protocol, ProtocolVersion)
	}
	switch r.Kind {
	case kindHello, kindLook, kindPropose, kindApply, kindDrop, kindSave:
		return r, nil
	}
	return request{}, fmt.Errorf("rejected kind %.40q", r.Kind)
}
