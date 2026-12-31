package egg

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"
)

// Pick chooses one of the twelve, each as likely as the others.
func Pick(r *rand.Rand) Creature {
	return Creatures[r.IntN(len(Creatures))]
}

// Hatch hatches a new creature now, counts it in the collection and makes it
// the creature of this login, whether or not one hatched already.
func Hatch(p Places, r *rand.Rand, now time.Time) (Today, error) {
	c, err := LoadCollection(p.Collection)
	if err != nil {
		return Today{}, err
	}
	born := Pick(r)
	first := c.Add(born.Name, now.UTC())
	if err := writeFile(p.Collection, c, 0o600); err != nil {
		return Today{}, err
	}
	t := Today{Name: born.Name, At: now.UnixMilli(), Kinds: c.Kinds(), Of: len(Creatures), New: first}
	if err := writeFile(p.Today, t, 0o600); err != nil {
		return Today{}, err
	}
	return t, nil
}

// ReadToday gives the creature of this login, if one hatched already.
func ReadToday(path string) (Today, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Today{}, false, nil
	}
	if err != nil {
		return Today{}, false, err
	}
	var t Today
	if err := json.Unmarshal(b, &t); err != nil {
		return Today{}, false, nil // a broken file counts as none
	}
	if _, ok := Find(t.Name); !ok {
		return Today{}, false, nil
	}
	return t, true, nil
}

// Once gives the creature of this login and hatches it first if there is none.
// Each monitor's bar asks at about the same time, so only the first one to take
// the lock hatches; the others wait a moment for its answer. A lock left by a
// hatch that died is taken over after a few seconds.
func Once(p Places, r *rand.Rand, now func() time.Time) (Today, error) {
	if t, ok, err := ReadToday(p.Today); err != nil || ok {
		return t, err
	}
	if err := os.MkdirAll(filepath.Dir(p.Today), 0o700); err != nil {
		return Today{}, err
	}
	lock := p.Today + ".lock"
	start := now()
	for {
		f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			f.Close()
			defer os.Remove(lock)
			if t, ok, err := ReadToday(p.Today); err != nil || ok {
				return t, err
			}
			return Hatch(p, r, now())
		}
		if !errors.Is(err, fs.ErrExist) {
			return Today{}, err
		}
		if t, ok, err := ReadToday(p.Today); err != nil || ok {
			return t, err
		}
		if info, err := os.Stat(lock); err == nil && now().Sub(info.ModTime()) > 5*time.Second {
			os.Remove(lock)
			continue
		}
		if now().Sub(start) > 3*time.Second {
			return Today{}, errors.New("another hatch holds the lock and gave no answer")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
