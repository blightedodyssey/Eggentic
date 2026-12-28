package main

import (
	"errors"
	"fmt"

	"github.com/blightedodyssey/Eggentic/internal/pilot"
	"github.com/blightedodyssey/Eggentic/internal/tiles"
)

// click does what a click on a card and one on "Back" do. The 20 cases check
// the way there, and this checks what the panel runs for it.
func (d *desktop) click() (err error) {
	defer func() { err = errors.Join(err, d.Clear()) }()
	before, err := d.Before()
	if err != nil {
		return err
	}
	app, err := d.Open(pilot.TileWindow{Project: "site"})
	if err != nil {
		return err
	}
	const tile = 1 // not the one that has the keyboard already
	t := app.(*window).cards[tile].Target
	card := fmt.Sprintf("%s.%d", t.PaneID, t.ProcessGen)
	if err := d.lands(tiles.Show(d.Dir(), d, card), app.Window()); err != nil {
		return fmt.Errorf("a click on the card %s: %w", card, err)
	}
	if got, err := app.Key(); err != nil || got != tile {
		return errors.Join(fmt.Errorf("after the click a key goes to tile %d instead of %d", got+1, tile+1), err)
	}
	if err := d.lands(tiles.Back(d.Dir(), d), before); err != nil {
		return fmt.Errorf("a click on Back: %w", err)
	}
	return nil
}

func (d *desktop) lands(r tiles.Result, window string) error {
	at, err := d.ActiveWindow()
	if !r.Went || at != window {
		return errors.Join(fmt.Errorf("it leads to window %q instead of %q (%s: %s)", at, window, r.Outcome.Decision, r.Outcome.Reason), err)
	}
	return err
}
