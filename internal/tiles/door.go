package tiles

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/ipc"
)

// DoorProtocol is what an app's door speaks: one JSON object on each line, and
// one answer to each. It has two words, look and show. No other is ever sent.
const DoorProtocol = "borderline.door.v1"

// patience is how long to wait for an app. It asks the compositor for its own
// window meanwhile, which can take a second.
const patience = 4 * time.Second

type doorRequest struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	Tile     string `json:"tile,omitempty"`
}

// place is where an app is now.
type place struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	Tile     string `json:"tile"`   // the one with the keyboard, or "" when all have it
	Window   string `json:"window"` // the compositor's name for it, or "" when it can't tell
	Busy     bool   `json:"busy"`   // it would refuse to show another tile now
	Why      string `json:"why"`    // for a refusal
}

// ask looks where the app behind this door is, after it has gone to a tile when
// one is named.
func ask(path, tile string) (place, error) {
	conn, err := net.DialTimeout("unix", path, patience)
	if err != nil {
		return place{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(patience))
	req := doorRequest{Protocol: DoorProtocol, Kind: "look"}
	if tile != "" {
		req.Kind, req.Tile = "show", tile
	}
	if err := ipc.WriteBoundedFrame(conn, req); err != nil {
		return place{}, err
	}
	raw, err := ipc.ReadBoundedFrame(bufio.NewReader(conn))
	if err != nil {
		return place{}, err
	}
	var p place
	switch err := json.Unmarshal(raw, &p); {
	case err != nil:
		return place{}, fmt.Errorf("the app's door says something unreadable: %w", err)
	case p.Protocol != DoorProtocol:
		return place{}, fmt.Errorf("the app's door speaks %.40q, not %s", p.Protocol, DoorProtocol)
	case p.Kind != "here":
		return place{}, fmt.Errorf("the app does not go there: %.100q", p.Why)
	}
	return p, nil
}
