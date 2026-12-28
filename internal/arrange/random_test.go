package arrange

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"

	"github.com/blightedodyssey/Eggentic/internal/hyprtest"
)

// TestAnyLayoutComesBack saves random spaces, mixes them up, and restores and
// undoes them. All windows have to be usable each time, and at the exact place
// where the same windows are there.
func TestAnyLayoutComesBack(t *testing.T) {
	apps := []string{"editor", "terminal", "terminal", "mail", "notes"}
	rounds := uint64(60)
	if n, err := strconv.ParseUint(os.Getenv("ARRANGE_LAYOUTS"), 10, 32); err == nil {
		rounds = n
	}
	for seed := range rounds {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(seed, 1))
			b := newBench(t)
			var all []*hyprtest.Window
			for i := range 2 + r.IntN(4) {
				b.d.Edit(func() {
					if len(all) > 0 {
						b.d.Focused = all[r.IntN(len(all))].Address
					}
				})
				all = append(all, b.d.Open(apps[i], fmt.Sprint(i), 1))
			}
			for _, w := range all {
				b.d.ByHand(w, r.IntN(200)-100, r.IntN(120)-60)
			}
			if len(b.squeezed(1)) > 0 {
				t.Skip("one window is too small from the start")
			}
			p, _ := b.open(1)
			p.save(1)
			places := map[string]hyprtest.Rect{}
			for _, w := range all {
				places[w.Address] = b.get(w).Rect
			}
			for range 4 {
				w := all[r.IntN(len(all))]
				switch r.IntN(4) {
				case 0:
					if o := all[r.IntN(len(all))]; o != w && !b.get(w).Floating && !b.get(o).Floating && b.get(o).Workspace == b.get(w).Workspace {
						p.send(request{Kind: kindLook, Space: b.get(w).Workspace})
						p.wait(kindScene)
						p.do(request{Change: "swap", Window: w.Address, Other: o.Address})
					}
				case 1:
					b.d.ByHand(w, r.IntN(400)-200, r.IntN(300)-150)
				case 2:
					if !b.get(w).Pinned {
						p.send(request{Kind: kindLook, Space: b.get(w).Workspace})
						p.wait(kindScene)
						p.do(request{Change: "pin", Window: w.Address})
					}
				case 3:
					if got := b.get(w); !got.Pinned && got.Workspace == 1 {
						p.send(request{Kind: kindLook, Space: 1})
						p.wait(kindScene)
						p.do(request{Change: "space", Window: w.Address, Space: 2})
					}
				}
			}
			mixed := map[string]hyprtest.Window{}
			for _, w := range all {
				mixed[w.Address] = b.get(w)
			}
			p.do(request{Change: "restore", Layout: "space-1"})
			for _, w := range all {
				if got := b.get(w); !near(got.Rect, places[w.Address]) || got.Floating || got.Workspace != 1 {
					t.Errorf("restore: %s %s is at %+v, want %+v", w.Class, w.Title, got, places[w.Address])
				}
			}
			p.do(request{Change: "undo"})
			for _, w := range all {
				got, was := b.get(w), mixed[w.Address]
				if got.Workspace != was.Workspace || got.Floating != was.Floating || got.Pinned != was.Pinned || (was.Workspace == 1 && !near(got.Rect, was.Rect)) {
					t.Errorf("undo: %s %s is %+v, was %+v", w.Class, w.Title, got, was)
				}
			}
			if len(all) > 2 {
				b.d.Close(all[1].Address)
				p.do(request{Change: "restore", Layout: "space-1"})
				b.usable(1)
			}
			b.d.Open("stranger", "", 1)
			p.do(request{Change: "restore", Layout: "space-1"})
			b.usable(1)
		})
	}
}
