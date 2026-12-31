package egg

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func places(t *testing.T) Places {
	d := t.TempDir()
	return Places{Collection: filepath.Join(d, "state", "eggentic", "collection.json"), Today: filepath.Join(d, "run", "eggentic", "today.json")}
}

func seeded(n uint64) *rand.Rand { return rand.New(rand.NewPCG(n, n+1)) }

var drawing = regexp.MustCompile(`^[.#+]+$`)

func checkDrawing(t *testing.T, name string, rows []string) {
	t.Helper()
	if len(rows) != 9 {
		t.Errorf("%s: %d rows, want 9 like the bar's egg", name, len(rows))
	}
	for _, r := range rows {
		if len(r) != len(rows[0]) {
			t.Errorf("%s: rows of different lengths", name)
		}
		if !drawing.MatchString(r) {
			t.Errorf("%s: %q has a cell that is none of . # +", name, r)
		}
	}
	if len(rows[0]) > 11 {
		t.Errorf("%s: %d cells wide, more than fits beside the label", name, len(rows[0]))
	}
	if !strings.ContainsAny(rows[0], "#+") || !strings.ContainsAny(rows[len(rows)-1], "#+") {
		t.Errorf("%s: an empty first or last row", name)
	}
}

func TestThirteenCreatures(t *testing.T) {
	if len(Creatures) != 13 {
		t.Fatalf("%d creatures, want the first 13", len(Creatures))
	}
	seen := map[string]bool{}
	for _, c := range Creatures {
		if c.Name == "" || seen[c.Name] {
			t.Errorf("name %q empty or twice", c.Name)
		}
		seen[c.Name] = true
		checkDrawing(t, c.Name, c.Rows)
		art := strings.Join(c.Rows, "")
		if !strings.Contains(art, "#") || !strings.Contains(art, "+") {
			t.Errorf("%s: wears only one of the two colours", c.Name)
		}
	}
	if len(Frames) != 3 {
		t.Fatalf("%d frames, want egg, crack and open shell", len(Frames))
	}
	for i, f := range Frames {
		checkDrawing(t, "frame "+string(rune('0'+i)), f)
	}
}

// The bar draws from Creatures.js, so it must hold the same drawings.
func TestTheBarHasTheSameDrawings(t *testing.T) {
	b, err := os.ReadFile("../../shell/plugins/borderline.panel/Creatures.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	begin, end := strings.Index(s, "// art:begin"), strings.Index(s, "// art:end")
	if begin < 0 || end < begin {
		t.Fatal("Creatures.js has no art:begin and art:end")
	}
	art := s[begin+len("// art:begin") : end]
	cr, fr, ok := strings.Cut(art, "var FRAMES =")
	if !ok {
		t.Fatal("Creatures.js has no FRAMES")
	}
	cr = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cr), "var CREATURES ="))
	var js []struct {
		Name  string   `json:"name"`
		Label string   `json:"label"`
		Rows  []string `json:"rows"`
	}
	if err := json.Unmarshal([]byte(cr), &js); err != nil {
		t.Fatalf("CREATURES: %v", err)
	}
	var frames [][]string
	if err := json.Unmarshal([]byte(strings.TrimSpace(fr)), &frames); err != nil {
		t.Fatalf("FRAMES: %v", err)
	}
	if len(js) != len(Creatures) {
		t.Fatalf("Creatures.js has %d creatures, creatures.go %d", len(js), len(Creatures))
	}
	for i, c := range Creatures {
		if js[i].Name != c.Name || strings.Join(js[i].Rows, "/") != strings.Join(c.Rows, "/") {
			t.Errorf("%s is drawn differently in Creatures.js", c.Name)
		}
		if want := c.Label(); (js[i].Label != "" && js[i].Label != want) || (js[i].Label == "" && want != c.Name) {
			t.Errorf("%s: Creatures.js shows it as %q, creatures.go as %q", c.Name, js[i].Label, want)
		}
	}
	for i, f := range Frames {
		if i >= len(frames) || strings.Join(frames[i], "/") != strings.Join(f, "/") {
			t.Errorf("frame %d is drawn differently in Creatures.js", i)
		}
	}
}

func TestOnceHatchesOnceALogin(t *testing.T) {
	p := places(t)
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	first, err := Once(p, seeded(1), clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := Find(first.Name); !ok || first.At != now.UnixMilli() || !first.New || first.Kinds != 1 || first.Of != 13 {
		t.Fatalf("first hatch: %+v", first)
	}
	now = now.Add(time.Hour)
	again, err := Once(p, seeded(2), clock)
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatalf("asked again it hatched anew: %+v, then %+v", first, again)
	}
	c, err := LoadCollection(p.Collection)
	if err != nil || c.Hatches != 1 || len(c.Kept) != 1 || c.Kept[0].Name != first.Name || c.Kept[0].Count != 1 {
		t.Fatalf("collection after one login: %+v, %v", c, err)
	}
}

// Each monitor's bar asks at once; one creature comes out, not one each.
func TestBarsAskingTogetherGetOneCreature(t *testing.T) {
	p := places(t)
	var wg sync.WaitGroup
	got := make([]Today, 8)
	errs := make([]error, 8)
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got[i], errs[i] = Once(p, seeded(uint64(i)), time.Now)
		}(i)
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if got[i] != got[0] {
			t.Fatalf("bar %d got %+v, bar 0 %+v", i, got[i], got[0])
		}
	}
	c, _ := LoadCollection(p.Collection)
	if c.Hatches != 1 {
		t.Fatalf("%d hatches for one login", c.Hatches)
	}
	if _, err := os.Stat(p.Today + ".lock"); !os.IsNotExist(err) {
		t.Fatalf("the lock was left behind: %v", err)
	}
}

func TestALockLeftByADeadHatchIsTakenOver(t *testing.T) {
	p := places(t)
	os.MkdirAll(filepath.Dir(p.Today), 0o700)
	lock := p.Today + ".lock"
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	os.Chtimes(lock, old, old)
	if _, err := Once(p, seeded(3), time.Now); err != nil {
		t.Fatal(err)
	}
}

func TestTheCollectionCountsEveryKind(t *testing.T) {
	p := places(t)
	r := seeded(4)
	at := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	news := 0
	for i := 0; i < 200; i++ {
		today, err := Hatch(p, r, at.Add(time.Duration(i)*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if today.New {
			news++
		}
	}
	c, err := LoadCollection(p.Collection)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for i, k := range c.Kept {
		total += k.Count
		if !k.First.Before(k.Last) && k.Count > 1 {
			t.Errorf("%s: first %v, last %v", k.Name, k.First, k.Last)
		}
		if i > 0 && order(c.Kept[i-1].Name) > order(k.Name) {
			t.Errorf("the collection is out of order at %s", k.Name)
		}
	}
	if c.Hatches != 200 || total != 200 || news != len(c.Kept) || c.Kinds() != 13 {
		t.Fatalf("hatches %d, counted %d, new kinds %d, kept %d, kinds %d", c.Hatches, total, news, len(c.Kept), c.Kinds())
	}
}

func TestEachKindIsAsLikely(t *testing.T) {
	r := seeded(5)
	n := map[string]int{}
	for i := 0; i < 13000; i++ {
		n[Pick(r).Name]++
	}
	for _, c := range Creatures {
		if n[c.Name] < 850 || n[c.Name] > 1150 {
			t.Errorf("%s came out %d times in 13000", c.Name, n[c.Name])
		}
	}
}

func TestABrokenCollectionIsNeverWrittenOver(t *testing.T) {
	p := places(t)
	os.MkdirAll(filepath.Dir(p.Collection), 0o700)
	broken := []byte("{not json")
	os.WriteFile(p.Collection, broken, 0o600)
	if _, err := Hatch(p, seeded(6), time.Now()); err == nil {
		t.Fatal("hatched over a collection it can't read")
	}
	if b, _ := os.ReadFile(p.Collection); !bytes.Equal(b, broken) {
		t.Fatal("the broken collection was changed")
	}
	if _, ok, _ := ReadToday(p.Today); ok {
		t.Fatal("a creature of the day without a collection")
	}
}

func TestAnUnknownCreatureOfTheDayCountsAsNone(t *testing.T) {
	p := places(t)
	os.MkdirAll(filepath.Dir(p.Today), 0o700)
	os.WriteFile(p.Today, []byte(`{"name":"Nobody","at":1}`), 0o600)
	if _, ok, err := ReadToday(p.Today); ok || err != nil {
		t.Fatalf("ok %v, err %v", ok, err)
	}
}

func TestTheThemeIsRead(t *testing.T) {
	th, err := ReadTheme("../../themes/eggentic-preview/colors.toml")
	if err != nil {
		t.Fatal(err)
	}
	if th != Fallback {
		t.Fatalf("eggentic-preview reads as %+v, want %+v", th, Fallback)
	}
	f := filepath.Join(t.TempDir(), "colors.toml")
	os.WriteFile(f, []byte("accent = \"#zzzzzz\"\n"), 0o600)
	if _, err := ReadTheme(f); err == nil {
		t.Fatal("a colour that is no colour was taken")
	}
}

func TestTheSheetIsAPicture(t *testing.T) {
	var d [][]string
	var inks []Ink
	for _, c := range Creatures {
		d = append(d, c.Rows)
		inks = append(inks, Fallback.CreatureInk())
	}
	var b bytes.Buffer
	if err := Sheet(&b, Fallback, d, inks, 6, 3); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Dx(); got != 6*(10+4)*3 {
		t.Fatalf("width %d", got)
	}
	if got := img.Bounds().Dy(); got != 3*(9+4)*3 { // 13 creatures, 6 to a row

		t.Fatalf("height %d", got)
	}
}

// The twelve keep their places and Patch, the dog, comes last, so the egg can
// hatch it and old collections keep their order.
func TestTheDogComesLastAndTheTwelveKeepTheirOrder(t *testing.T) {
	want := []string{"Bytebat", "Kernel Kit", "Debuggle", "Squidlet", "Gloop", "Hoot Loop", "Daemon",
		"Frogram", "Bitbot", "Forkfox", "Rubber Duck", "Dragling", "Patch"}
	for i, c := range Creatures {
		if i >= len(want) || c.Name != want[i] {
			t.Fatalf("creature %d is %q, want %q", i, c.Name, want[min(i, len(want)-1)])
		}
	}
	if _, ok := Find("Patch"); !ok {
		t.Fatal("the dog cannot be found by its id")
	}
	r := seeded(6)
	for i := 0; i < 2000; i++ {
		if Pick(r).Name == "Patch" {
			return
		}
	}
	t.Fatal("the egg never hatched the dog in 2000 tries")
}

// Squidlet is shown as Inky, but its id stays, so collections that hold it
// still count it.
func TestSquidletIsShownAsInkyAndKeepsItsId(t *testing.T) {
	c, ok := Find("Squidlet")
	if !ok {
		t.Fatal("Squidlet's id is gone")
	}
	if c.Label() != "Inky" || Label("Squidlet") != "Inky" {
		t.Fatalf("Squidlet is shown as %q", c.Label())
	}
	if _, ok := Find("Inky"); ok {
		t.Fatal("Inky became an id; only the shown name changes")
	}
	for _, k := range Creatures {
		if k.Name != "Squidlet" && k.Label() != k.Name {
			t.Errorf("%s is shown as %q", k.Name, k.Label())
		}
	}
	p := places(t)
	at := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	old := Collection{Version: 1}
	old.Add("Squidlet", at)
	if err := writeFile(p.Collection, old, 0o644); err != nil {
		t.Fatal(err)
	}
	back, err := LoadCollection(p.Collection)
	if err != nil || back.Kinds() != 1 {
		t.Fatalf("a collection with Squidlet: %+v, %v", back, err)
	}
}
