package tiles

import (
	"os"
	"strings"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/queue"
)

// desk is a desktop with a few windows.
type desk struct {
	windows map[string]string // the program in each
	active  string
	went    []string
}

func (d *desk) ListWindows() (all []queue.CompositorWindow, _ error) {
	for id, app := range d.windows {
		all = append(all, queue.CompositorWindow{WindowID: id, AppID: app})
	}
	return all, nil
}
func (d *desk) ActiveWindow() (string, error) { return d.active, nil }
func (d *desk) FocusWindow(id string) error {
	d.active, d.went = id, append(d.went, id)
	return nil
}

func here(tile, window string) string {
	return `{"protocol":"borderline.door.v1","kind":"here","tile":"` + tile + `","window":"` + window + `"}`
}

func card(id string) string {
	return items(`{"id":"` + id + `","project_id":"site","agent_name":"Claude","state":"blocked","summary":"","trusted_structured_approval":true}`)
}

func newDesk() *desk {
	return &desk{windows: map[string]string{"0xa": "notes", "0xb": "term", "0xc": "term"}, active: "0xa"}
}

func TestShowAndBack(t *testing.T) {
	a, d := newApp(t), newDesk()
	a.says(a.source("w"), ack, card("1.claude.3"))
	a.says(a.door("w"), here("1.claude.3", "0xb"))
	a.says(a.source("v"), ack, card("2.agy.1"))
	a.says(a.door("v"), here("2.agy.1", "0xc"))

	if res := Back(a.dir, d); res.Went || res.Why != "gone" || res.Back {
		t.Fatalf("there is nowhere to go back to yet: %+v", res)
	}
	if res := Show(a.dir, d, "w/1.claude.3"); !res.Went || !res.Back || res.Why != "" || d.active != "0xb" {
		t.Fatalf("%+v %+v", res, d)
	}
	if info, err := os.Stat(backFile(a.dir)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	// Going to a tile of the window it is in keeps the way back.
	if res := Show(a.dir, d, "w/1.claude.3"); !res.Went || !res.Back || d.active != "0xb" {
		t.Fatalf("%+v %+v", res, d)
	}
	if res := Back(a.dir, d); !res.Went || res.Back || d.active != "0xa" {
		t.Fatalf("%+v %+v", res, d)
	}
	if res := Back(a.dir, d); res.Went || res.Why != "gone" || res.Back || d.active != "0xa" {
		t.Fatalf("it goes back twice: %+v %+v", res, d)
	}
	// The way back is the last window that was left.
	Show(a.dir, d, "w/1.claude.3")
	Show(a.dir, d, "v/2.agy.1")
	if res := Back(a.dir, d); !res.Went || d.active != "0xb" {
		t.Fatalf("%+v %+v", res, d)
	}
}

// Whatever is wrong, it stays where it is and the panel can say why.
func TestShowNot(t *testing.T) {
	for name, x := range map[string]struct{ card, items, door, why string }{
		"another run":       {"w/1.claude.2", card("1.claude.3"), here("1.claude.3", "0xb"), "gone"},
		"no such tile":      {"w/9.claude.3", card("1.claude.3"), here("1.claude.3", "0xb"), "gone"},
		"no such window":    {"x/1.claude.3", card("1.claude.3"), here("1.claude.3", "0xb"), "gone"},
		"outside":           {"../sources/w/1.claude.3", card("1.claude.3"), here("1.claude.3", "0xb"), "gone"},
		"no tile":           {"w", card("1.claude.3"), here("1.claude.3", "0xb"), "gone"},
		"nothing":           {"", card("1.claude.3"), here("1.claude.3", "0xb"), "gone"},
		"busy":              {"w/1.claude.3", card("1.claude.3"), strings.Replace(here("1.claude.3", "0xb"), "}", `,"busy":true}`, 1), "busy"},
		"in no window":      {"w/1.claude.3", card("1.claude.3"), here("1.claude.3", ""), "nowhere"},
		"no door":           {"w/1.claude.3", card("1.claude.3"), "", "nowhere"},
		"a window too many": {"w/1.claude.3", card("1.claude.3"), here("1.claude.3", "0xf"), "failed"},
		"out of date":       {"w/1.claude.3", strings.Replace(card("1.claude.3"), `"stale":false`, `"stale":true`, 1), here("1.claude.3", "0xb"), "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			a, d := newApp(t), newDesk()
			a.says(a.source("w"), ack, x.items)
			if x.door != "" {
				a.says(a.door("w"), x.door)
			}
			res := Show(a.dir, d, x.card)
			if res.Went || res.Why != x.why || res.Back || len(d.went) != 0 {
				t.Fatalf("%+v %+v", res, d)
			}
		})
	}
}

// The app refuses after its window was brought to the front already. Then the
// window from before has the keyboard again, and an older way back is kept.
func TestShowRefused(t *testing.T) {
	a, d := newApp(t), newDesk()
	remember(a.dir, queue.PriorFocus{WindowID: "0xc", AppID: "term", Valid: true})
	a.says(a.source("w"), ack, card("1.claude.3"))
	a.says(a.door("w"), here("2.agy.1", "0xb"))
	if res := Show(a.dir, d, "w/1.claude.3"); res.Went || res.Why != "failed" || !res.Back || d.active != "0xa" {
		t.Fatalf("%+v %+v", res, d)
	}
	if res := Back(a.dir, d); !res.Went || d.active != "0xc" {
		t.Fatalf("%+v %+v", res, d)
	}
}

// A closed window is never opened again, and its number may belong to another
// program by now.
func TestBackIsClosed(t *testing.T) {
	for name, change := range map[string]func(*desk){
		"closed":          func(d *desk) { delete(d.windows, "0xa") },
		"another program": func(d *desk) { d.windows["0xa"] = "browser" },
	} {
		t.Run(name, func(t *testing.T) {
			a, d := newApp(t), newDesk()
			a.says(a.source("w"), ack, card("1.claude.3"))
			a.says(a.door("w"), here("1.claude.3", "0xb"))
			Show(a.dir, d, "w/1.claude.3")
			change(d)
			if res := Back(a.dir, d); res.Went || res.Why != "gone" || res.Back || d.active != "0xb" {
				t.Fatalf("%+v %+v", res, d)
			}
			if _, err := os.Stat(backFile(a.dir)); !os.IsNotExist(err) {
				t.Fatal("the way back is still written down:", err)
			}
		})
	}
}

func TestBackFileIsNonsense(t *testing.T) {
	a, d := newApp(t), newDesk()
	for _, x := range []string{"", "{", `[]`, `{"window_id":"0xb"}`, `{"valid":true}`} {
		if err := os.WriteFile(backFile(a.dir), []byte(x), 0o600); err != nil {
			t.Fatal(err)
		}
		if res := Back(a.dir, d); res.Went || len(d.went) != 0 {
			t.Errorf("%q: %+v %+v", x, res, d)
		}
	}
}
