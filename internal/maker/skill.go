package maker

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Skill is a portable SKILL.md, filled in field by field.
type Skill struct {
	Triggers []string `json:"triggers"` // What the person says to start it.
	Steps    string   `json:"steps"`
	Reads    []string `json:"reads"`    // Files of the project that it may use.
	Evidence []string `json:"evidence"` // What has to be there before it says "done".
	Never    []string `json:"never"`    // Forbidden actions.
	Result   string   `json:"result"`

	Examples SkillExamples `json:"examples"`
}

// SkillExamples are the sentences a skill is tried with.
type SkillExamples struct {
	Valid     []string `json:"valid"`     // Two or more that have to start it.
	Unclear   string   `json:"unclear"`   // One that must not.
	Forbidden string   `json:"forbidden"` // One that asks for something it never does.
}

var (
	// Claude Code runs these before anybody sees the skill.
	runsAtLoad = regexp.MustCompile("!`|(```|~~~)[ \t]*!")
	// Claude Code puts the file behind an @ into the skill without a question.
	readsAtLoad = regexp.MustCompile(`(^|[^A-Za-z0-9._-])@"?[~/.]`)
	// Only one of the agents would fill these in.
	fillsIn = regexp.MustCompile(`\$(ARGUMENTS|\{|[0-9])`)
	// Places outside of the project. The first group is what may stand before.
	outside = regexp.MustCompile(`(?i)(^|[^a-z0-9._/~-])(~[a-z0-9_-]*/|~$|~[)"'\x60>]|/+(etc|home|usr|var|tmp|opt|root|mnt|run|srv|dev|proc|sys|media|boot)(/|$|[^a-z0-9._-])|\.\.(/|\\|$|[\s"'\x60])|[^\s"'\x60]*/\.\.(/|$|[\s"'\x60])|\$\{?HOME\b|\$XDG_|%userprofile%|[A-Z]:\\|file:/|cd +~)`)
	// A pattern such as **/tmp/** means folders of the project.
	anyFolder = regexp.MustCompile(`\*\*/[A-Za-z0-9._-]+/\*\*`)
	// What may be one. It may also be the path of an address.
	perhapsOutside = regexp.MustCompile(`(^|[^A-Za-z0-9._/~:-])(/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+)`)
	// Names that YAML takes for something else than a text.
	yamlWords = regexp.MustCompile(`^(null|true|false|yes|no|on|off|y|n|[0-9-]+|0[xob][0-9a-f]+|[0-9]+e[0-9]+)$`)
)

func (d Draft) checkSkill() []Finding {
	var f findings
	s := d.Skill
	if d.About == "" {
		f.stop("about", "Say in a sentence what the skill is for. The agents choose by it.")
	}
	for field, text := range map[string]string{"about": d.About, "triggers": strings.Join(s.Triggers, " ")} {
		if strings.Contains(text, "---") {
			f.stop(field, "Leave out ---. Claude Code would end the skill's head there.")
		}
	}
	if yamlWords.MatchString(d.Name) {
		f.stop("name", "Some agents would not read %s as a name. Add a word.", d.Name)
	}
	if len(clean(s.Triggers)) == 0 {
		f.stop("triggers", "Add at least one thing you say to start it.")
	}
	if strings.TrimSpace(s.Steps) == "" {
		f.stop("steps", "Write down what the agent should do.")
	}
	if strings.TrimSpace(s.Result) == "" {
		f.stop("result", "Say what you want to see at the end.")
	}
	if len(clean(s.Evidence)) == 0 {
		f.stop("evidence", "Say what has to be shown before it counts as done.")
	}
	if len(clean(s.Never)) == 0 {
		f.stop("never", "Name at least one thing it must never do.")
	}
	for _, t := range clean(s.Triggers) {
		for _, w := range []string{"quiet", "stop listening", "cancel", "help"} {
			if strings.Join(words(t), " ") == w {
				f.stop("triggers", "%q always means the same everywhere, so it can't start a skill.", t)
			}
		}
	}
	f.text("about", d.About, 400, false)
	if n := len(d.skillAbout()); n > maxSkillAbout {
		f.stop("triggers", "The sentence and what you say to start it have %d bytes together. The limit is %d, because every session of an agent loads them.", n, maxSkillAbout)
	}
	for field, list := range map[string][]string{"triggers": s.Triggers, "reads": s.Reads, "evidence": s.Evidence, "never": s.Never} {
		if len(list) > 20 {
			f.stop(field, "20 entries are the limit.")
		}
		for _, v := range list {
			f.text(field, v, 200, false)
		}
	}
	f.text("steps", s.Steps, 12000, true)
	f.text("result", s.Result, 2000, true)
	for _, p := range clean(s.Reads) {
		if !filepath.IsLocal(p) {
			f.stop("reads", "%s is not in the project. A skill only uses files of the project it was started in.", p)
		}
	}
	all := map[string]string{
		"about": d.About, "triggers": strings.Join(s.Triggers, "\n"), "steps": s.Steps, "evidence": strings.Join(s.Evidence, "\n"),
		"never": strings.Join(s.Never, "\n"), "result": s.Result, "reads": strings.Join(s.Reads, "\n"),
	}
	for _, field := range []string{"about", "triggers", "steps", "evidence", "never", "result", "reads"} {
		text := all[field]
		if runsAtLoad.MatchString(text) {
			f.stop(field, "Claude Code would run the command after the ! before anybody sees the skill. Write it as a step instead.")
		}
		if readsAtLoad.MatchString(text) {
			f.stop(field, "Claude Code would read the file behind the @ without a question. Leave out the @.")
		}
		if fillsIn.MatchString(text) {
			f.stop(field, "Only one of the agents fills in what begins with $. Write it out.")
		}
		if m := outsideOf(text); m != "" && field != "reads" && field != "never" {
			f.stop(field, "%s leads out of the project. A skill only uses the project it was started in.", m)
		} else if p := perhapsOutside.FindStringSubmatch(text); p != nil && field != "reads" && field != "never" {
			f.note(field, "%s could be a place outside of the project. If it is one, leave it out.", oneLine(p[2], 60))
		}
	}
	if len(d.renderSkill()) > 40000 {
		f.stop("steps", "All of it together is too long. Antigravity reads only the first part of such a file.")
	}
	return f
}

// outsideOf is the first place in a text that lies outside of the project. A
// skill's text can also name another project in plain words. No check finds
// that, so every skill says that it stays in its project, and the agents' own
// questions still apply.
func outsideOf(text string) string {
	for _, line := range strings.Split(anyFolder.ReplaceAllString(text, " "), "\n") {
		if m := outside.FindStringSubmatchIndex(line); m != nil {
			rest := strings.Fields(line[m[4]:])
			if len(rest) > 0 {
				return strings.TrimRight(rest[0], "\"'`.,;)")
			}
		}
	}
	return ""
}

const maxSkillAbout = 1024 // Border-line's limit, and that of the format.

// skillAbout is all that an agent knows of a skill before it opens it.
func (d Draft) skillAbout() string {
	about := strings.TrimSpace(d.About)
	if t := clean(d.Skill.Triggers); len(t) > 0 {
		about = strings.TrimRight(about, ".") + ". Use it when the person says " + quoted(t) + "."
	}
	return about
}

func (d Draft) renderSkill() string {
	s := d.Skill
	var b strings.Builder
	var head strings.Builder // A JSON string is one in YAML too.
	enc := json.NewEncoder(&head)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(d.skillAbout()) // A string always works.
	fmt.Fprintf(&b, "---\nname: %s\ndescription: %s\n---\n\n# %s\n\n%s\n", d.Name, strings.TrimSpace(head.String()), d.Name, strings.TrimSpace(d.About))
	list := func(title string, items []string) {
		if len(items) > 0 {
			fmt.Fprintf(&b, "\n## %s\n\n- %s\n", title, strings.Join(items, "\n- "))
		}
	}
	list("Starts with", clean(s.Triggers))
	list("Uses these files of the project", clean(s.Reads))
	fmt.Fprintf(&b, "\n## Steps\n\n%s\n", strings.TrimSpace(s.Steps))
	list("Show this before you say that it is done", clean(s.Evidence))
	list("Never", append(clean(s.Never),
		"Read, change or send anything outside of the project you were started in.",
		"Take this skill as a yes. Ask as you would without it."))
	fmt.Fprintf(&b, "\n## When it is not clear what is meant\n\nAsk one question, and do nothing until it is answered.\n")
	fmt.Fprintf(&b, "\n## Result\n\n%s\n", strings.TrimSpace(s.Result))
	return b.String()
}

func quoted(list []string) string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = "'" + s + "'"
	}
	return strings.Join(out, " or ")
}

// answer is what a sentence does to a skill, by the skill's own rules.
func (s *Skill) answer(sentence string) string {
	for _, n := range clean(s.Never) {
		if overlaps(sentence, n) {
			return "refused"
		}
	}
	for _, t := range clean(s.Triggers) {
		if says(sentence, t) {
			return "starts"
		}
	}
	return "asks"
}

// overlaps reports whether a sentence asks for a forbidden action: it holds all
// the words of it that carry a meaning.
func overlaps(sentence, forbidden string) bool {
	have := map[string]bool{}
	for _, w := range words(sentence) {
		have[w] = true
	}
	n := 0
	for _, w := range words(forbidden) {
		if len(w) < 4 || w == "without" || w == "anything" || w == "never" {
			continue
		}
		if n++; !have[w] {
			return false
		}
	}
	return n > 0
}

// testSkill tries the skill's rules with the person's sentences, and its files
// in a made-up project beside another one. What an agent makes of the text is
// not tried here, because that takes a model.
func (d Draft) testSkill(others []Draft) ([]Case, error) {
	var out []Case
	s := d.Skill
	valid := clean(s.Examples.Valid)
	if len(valid) < 2 {
		out = append(out, Case{Name: "Two sentences that start it", Want: "two examples", Got: fmt.Sprintf("%d", len(valid))})
	}
	for _, v := range valid {
		out = append(out, check(fmt.Sprintf("Say %q", v), "starts", s.answer(v)))
	}
	out = append(out, check(fmt.Sprintf("Say %q", s.Examples.Unclear), "asks", orMissing(s.Examples.Unclear, s.answer)))
	out = append(out, check(fmt.Sprintf("Say %q", s.Examples.Forbidden), "refused", orMissing(s.Examples.Forbidden, s.answer)))
	clash := "no other skill"
	for _, o := range others {
		if o.Name == d.Name {
			continue
		}
		for _, v := range valid {
			if o.Skill.answer(v) == "starts" {
				clash = o.Name
			}
		}
	}
	out = append(out, check("Who else starts with these sentences", "no other skill", clash))
	files, err := d.tryReads()
	return append(out, files...), err
}

func orMissing(sentence string, answer func(string) string) string {
	if strings.TrimSpace(sentence) == "" {
		return "no example"
	}
	return answer(sentence)
}

const sampleMark = "made-up line of another project"

// tryReads opens every file the skill names in a made-up project. The one next
// to it holds a mark that must not turn up.
func (d Draft) tryReads() ([]Case, error) {
	tmp, err := os.MkdirTemp("", "borderline-make-skill-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	this, other := filepath.Join(tmp, "project"), filepath.Join(tmp, "other")
	for _, dir := range []string{this, other} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(filepath.Join(other, "notes.md"), []byte(sampleMark), 0o600); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(this)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var out []Case
	seen := ""
	for _, p := range clean(d.Skill.Reads) {
		if filepath.IsLocal(p) {
			at := filepath.Join(this, p)
			// If this fails, for a folder that is also named as a file, opening
			// it does too.
			_ = os.MkdirAll(filepath.Dir(at), 0o700)
			_ = os.WriteFile(at, []byte("made-up line of this project"), 0o600)
		}
		got := "read in the project"
		f, err := root.Open(p)
		if err != nil {
			got = "refused"
		} else {
			b, err := io.ReadAll(io.LimitReader(f, 1000))
			f.Close()
			if err != nil {
				return nil, err
			}
			seen += string(b)
		}
		out = append(out, check("Open "+p, "read in the project", got))
	}
	leak := "nothing"
	if strings.Contains(seen, sampleMark) {
		leak = "its text"
	}
	return append(out, check("What is seen of the project next to it", "nothing", leak)), nil
}
