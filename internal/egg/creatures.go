package egg

// The creatures that come out of the egg, drawn ahead of time. One string is one
// row: "#" takes the theme's accent, "+" its text colour, "." stays empty, so the
// eyes are holes that show what is behind. The same drawings are in
// shell/plugins/borderline.panel/Creatures.js for the bar; a test keeps the two
// the same.

// Creature is one kind that can hatch. Name is its id: the collection keeps it,
// so it never changes. Label gives the name people see.
type Creature struct {
	Name string
	Rows []string
}

// labels are the names people see where they differ from the id.
var labels = map[string]string{"Squidlet": "Inky"}

// Label is the name people see for this creature.
func (c Creature) Label() string { return Label(c.Name) }

// Label is the name people see for the creature with this id.
func Label(name string) string {
	if l, ok := labels[name]; ok {
		return l
	}
	return name
}

// Creatures are the first thirteen, in the order of the collection.
var Creatures = []Creature{
	{"Bytebat", []string{
		"..#....#..",
		"..######..",
		"#.#.##.#.#",
		"##########",
		"####++####",
		"###++++###",
		".#.####.#.",
		"...####...",
		"...#..#...",
	}},
	{"Kernel Kit", []string{
		"#.....#...",
		"##...##...",
		"#######...",
		"#.###.#..#",
		"+#####+..#",
		"#######.#.",
		"########..",
		"#######...",
		"#.#..#.#..",
	}},
	{"Debuggle", []string{
		"..#...#..",
		"..+++++..",
		"..+.+.+..",
		".###.###.",
		"##.#.#.##",
		"####.####",
		"#.##.##.#",
		".###.###.",
		"..#...#..",
	}},
	{"Squidlet", []string{
		"...###...",
		".#######.",
		"#########",
		"##.###.##",
		"#+#####+#",
		".#######.",
		".#.#.#.#.",
		"#..#..#..",
		".#..#..#.",
	}},
	{"Gloop", []string{
		"....##....",
		"...####...",
		"..######..",
		".##.##.##.",
		".########.",
		"#+######+#",
		"##########",
		"##########",
		".#.####.#.",
	}},
	{"Hoot Loop", []string{
		"#.......#",
		"##.....##",
		"#########",
		"#..###..#",
		"#..#+#..#",
		"#########",
		"#+++++++#",
		".#+++++#.",
		"..#...#..",
	}},
	{"Daemon", []string{
		"..####....",
		".######...",
		"##.##.##..",
		"########..",
		"#+#..#+###",
		"########..",
		".#######..",
		"..######..",
		"....#####.",
	}},
	{"Frogram", []string{
		".###..###.",
		".#.#..#.#.",
		"##########",
		"#+######+#",
		"##########",
		".#++++++#.",
		".########.",
		"##.####.##",
		"#..#..#..#",
	}},
	{"Bitbot", []string{
		"....+....",
		"....#....",
		".#######.",
		".#.###.#.",
		".#######.",
		".##+++##.",
		"#.#####.#",
		"#.#####.#",
		"..#...#..",
	}},
	{"Forkfox", []string{
		"#...#.....",
		"##.##.....",
		"#####...##",
		"#.#.#..###",
		"+###+.####",
		".###.####.",
		".########.",
		".#######..",
		".#.#.#.#..",
	}},
	{"Rubber Duck", []string{
		"..###.....",
		".#####....",
		".##.##....",
		"++#####...",
		"..#####..#",
		".########.",
		"##########",
		"#########.",
		".#######..",
	}},
	{"Dragling", []string{
		".+....+...",
		".######...",
		"##.##.#...",
		"########..",
		".+####...+",
		"..######+#",
		".#++++###.",
		".#++++##..",
		"..#..#....",
	}},
	{"Patch", []string{
		".#####....",
		"####++#...",
		"##.#.+#...",
		"###+###..#",
		"#######.##",
		"#.#######.",
		".####+#+#.",
		".########.",
		".#.#..#.#.",
	}},
}

// Frames are what the bar shows while the egg hatches, before the creature:
// the whole egg, the egg with a crack, and the shell broken open. They are the
// bar's egg, so here "#" is the text colour and "+" the accent, the other way
// round from the creatures. The first one is the egg of Pixels.js.
var Frames = [][]string{
	{ // egg
		"...##...",
		"..####..",
		".######.",
		".#.##.#.",
		"########",
		"#+####+#",
		"########",
		".######.",
		"..####..",
	},
	{ // cracked
		"...##...",
		"..##.#..",
		".####.#.",
		".#.##.#.",
		"######.#",
		"#+###.+#",
		"######.#",
		".######.",
		"..####..",
	},
	{ // open
		"##......",
		"###.....",
		".###....",
		"........",
		"........",
		"#..#.#.#",
		"##.#.###",
		"########",
		".######.",
	},
}

// Find gives the creature with that name.
func Find(name string) (Creature, bool) {
	for _, c := range Creatures {
		if c.Name == name {
			return c, true
		}
	}
	return Creature{}, false
}
