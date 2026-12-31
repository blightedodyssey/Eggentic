// eggentic-egg: the egg in the bar, the creature that hatches from it and the
// collection of every kind that hatched so far.
//
// The bar asks `eggentic-egg today` once, a few seconds after it is up, so the
// hatch is never on the way of the login. Nothing of it keeps running.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"time"

	"github.com/blightedodyssey/Eggentic/internal/egg"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "today":
		err = today()
	case "hatch":
		err = hatch()
	case "collection":
		err = collection(os.Args[2:])
	case "sheet":
		err = sheet(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "eggentic-egg:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `eggentic-egg: the egg in the bar and its creatures

Usage:
  eggentic-egg today                       The creature of this login as one line of JSON; hatches it if there is none yet
  eggentic-egg hatch                       Hatches a new one now (the bar shows it after its next start)
  eggentic-egg collection [--theme FILE]   Shows every kind that hatched so far, in the theme's colours
  eggentic-egg sheet OUT.png [--all] [--hatch NAME] [--theme FILE]
                                           Draws the collection (or all thirteen, or one hatch) as a picture`)
}

func places() (egg.Places, error) { return egg.DefaultPlaces() }

func dice() *rand.Rand {
	return rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(os.Getpid())))
}

func today() error {
	p, err := places()
	if err != nil {
		return err
	}
	t, err := egg.Once(p, dice(), time.Now)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(t)
}

func hatch() error {
	p, err := places()
	if err != nil {
		return err
	}
	t, err := egg.Hatch(p, dice(), time.Now())
	if err != nil {
		return err
	}
	news := ""
	if t.New {
		news = ", a new kind"
	}
	fmt.Printf("%s hatched%s. %d of %d kinds in the collection.\n", egg.Label(t.Name), news, t.Kinds, t.Of)
	return nil
}

func theme(file string) (egg.Theme, error) {
	if file == "" {
		file = egg.CurrentThemeFile()
	}
	if file == "" {
		return egg.Fallback, nil
	}
	return egg.ReadTheme(file)
}

// slots is one drawing per kind, in collection order: the creature if it hatched,
// and a faded egg if it didn't.
func slots(t egg.Theme, c egg.Collection, all bool) ([][]string, []egg.Ink, []string) {
	var d [][]string
	var inks []egg.Ink
	var labels []string
	for _, k := range egg.Creatures {
		kept, ok := c.Has(k.Name)
		if ok || all {
			d = append(d, k.Rows)
			inks = append(inks, t.CreatureInk())
			if ok {
				labels = append(labels, fmt.Sprintf("%s x%d", k.Label(), kept.Count))
			} else {
				labels = append(labels, k.Label())
			}
			continue
		}
		ink := t.EggInk()
		d = append(d, egg.Frames[0])
		inks = append(inks, egg.Ink{Main: t.Faded(ink.Main), Second: t.Faded(ink.Second)})
		labels = append(labels, "???")
	}
	return d, inks, labels
}

func collection(args []string) error {
	fs := flag.NewFlagSet("collection", flag.ExitOnError)
	file := fs.String("theme", "", "a colors.toml (default: the current Omarchy theme)")
	fs.Parse(args)
	t, err := theme(*file)
	if err != nil {
		return err
	}
	p, err := places()
	if err != nil {
		return err
	}
	c, err := egg.LoadCollection(p.Collection)
	if err != nil {
		return err
	}
	fmt.Printf("%d of %d kinds, %d hatches\n\n", c.Kinds(), len(egg.Creatures), c.Hatches)
	d, inks, labels := slots(t, c, false)
	for i := 0; i < len(d); i += 4 {
		end := min(i+4, len(d))
		egg.Terminal(os.Stdout, d[i:end], inks[i:end], labels[i:end])
		fmt.Println()
	}
	return nil
}

func sheet(args []string) error {
	if len(args) == 0 || args[0] == "" || args[0][0] == '-' {
		return fmt.Errorf("sheet needs the name of the picture first, like: eggentic-egg sheet eggs.png")
	}
	out := args[0]
	fs := flag.NewFlagSet("sheet", flag.ExitOnError)
	file := fs.String("theme", "", "a colors.toml (default: the current Omarchy theme)")
	all := fs.Bool("all", false, "all thirteen, hatched or not")
	one := fs.String("hatch", "", "the hatch of this kind, frame by frame")
	fs.Parse(args[1:])
	t, err := theme(*file)
	if err != nil {
		return err
	}
	var d [][]string
	var inks []egg.Ink
	cols := 6
	switch {
	case *one != "":
		k, ok := egg.Find(*one)
		if !ok {
			return fmt.Errorf("no creature is called %q", *one)
		}
		for _, f := range egg.Frames {
			d = append(d, f)
			inks = append(inks, t.EggInk())
		}
		d = append(d, k.Rows)
		inks = append(inks, t.CreatureInk())
		cols = len(d)
	case *all:
		d, inks, _ = slots(t, egg.Collection{Version: 1}, true)
	default:
		p, err := places()
		if err != nil {
			return err
		}
		c, err := egg.LoadCollection(p.Collection)
		if err != nil {
			return err
		}
		d, inks, _ = slots(t, c, false)
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := egg.Sheet(f, t, d, inks, cols, 12); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
