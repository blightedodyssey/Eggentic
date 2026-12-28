package maker

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// CLI is a program with fixed arguments in a fixed folder. A yes is bound to
// the path and the arguments, not to what is in the program, because the agents
// update themselves.
type CLI struct {
	Program string   `json:"program"`
	Args    []string `json:"args"`
	Resume  bool     `json:"resume"` // Go on with the last conversation. Agents only.
	Model   string   `json:"model"`  // Agents only.
	// Budget and Voice are kept with the profile and shown. No tool has a
	// setting that every agent keeps to, so nothing enforces them.
	Budget string `json:"budget"`
	Voice  string `json:"voice"`
}

// agentCLI is what a profile can set for one of the agents. Everything else on
// their command lines can change what they may do without asking, so a profile
// for an agent takes no other arguments.
type agentCLI struct {
	name    string
	resume  []string
	noModel bool // Its newest version has no option for it.
}

// From each tool's --help on 28 December 2026: Claude Code, Codex, Pi 1.12.0,
// Hermes 0.19.0, OpenCode 1.19.6 and 2. For Antigravity from its documentation.
var agentCLIs = map[string]agentCLI{
	"claude":   {"Claude Code", []string{"--continue"}, false},
	"codex":    {"Codex", []string{"resume", "--last"}, false},
	"agy":      {"Antigravity", []string{"--continue"}, false},
	"pi":       {"Pi", []string{"--continue"}, false},
	"hermes":   {"Hermes", []string{"--continue"}, false},
	"opencode": {"OpenCode", []string{"--continue"}, true},
}

// agentOf says which agent a program is, also under another name: by every link
// on the way to the file, and by the file of the agents that are installed.
func agentOf(program string) (agentCLI, bool) {
	at, err := find(program)
	if err != nil {
		at = program
	}
	for n := 0; n < 20; n++ {
		if a, ok := agentCLIs[filepath.Base(at)]; ok {
			return a, true
		}
		to, err := os.Readlink(at)
		if err != nil {
			break
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(at), to)
		}
		at = to
	}
	real, err := filepath.EvalSymlinks(at)
	if err != nil {
		return agentCLI{}, false
	}
	for name, a := range agentCLIs {
		if its, err := find(name); err == nil {
			if its, err = filepath.EvalSymlinks(its); err == nil && its == real {
				return a, true
			}
		}
	}
	return agentCLI{}, false
}

// agentAmong finds an agent that another program would start with options, such
// as a terminal or a tool that waits for something first.
func agentAmong(project string, args []string) (string, agentCLI) {
	all := strings.Fields(strings.Join(args, " "))
	for i, w := range all {
		if !slices.ContainsFunc(all[i+1:], func(s string) bool { return strings.HasPrefix(s, "-") }) {
			break
		}
		at := strings.Trim(w, `"'`)
		if strings.Contains(at, "/") && !filepath.IsAbs(at) {
			at = filepath.Join(project, at)
		}
		if a, ok := agentOf(at); ok {
			return w, a
		}
	}
	return "", agentCLI{}
}

var modelOK = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,99}$`)

func (d Draft) checkCLI() []Finding {
	var f findings
	c := d.CLI
	d.project(&f, true)
	agent, isAgent := agentOf(c.Program)
	real, err := resolve(c.Program)
	if err != nil {
		f.stop("program", "%s.", upper(err.Error()))
	}
	checkArgs(&f, real, c.Args)
	if text, a := agentAmong(d.Project, c.Args); text != "" {
		f.stop("args", "%s is %s. Name it as the program, without options.", text, a.name)
	}
	f.text("about", d.About, 400, false)
	f.text("budget", c.Budget, 100, false)
	f.text("voice", c.Voice, 100, false)
	switch {
	case isAgent && len(c.Args) > 0:
		f.stop("args", "%s takes no other arguments from a profile, because some of them let it act without asking you.", agent.name)
	case !isAgent && c.Resume:
		f.stop("resume", "Only an agent has a conversation to go on with.")
	case !isAgent && c.Model != "":
		f.stop("model", "Only an agent has a model.")
	case agent.noModel && c.Model != "":
		f.stop("model", "%s takes no model when it starts. Choose it in %s itself.", agent.name, agent.name)
	}
	if c.Model != "" && !modelOK.MatchString(c.Model) {
		f.stop("model", "%q can't be the name of a model.", c.Model)
	}
	if c.Budget != "" || c.Voice != "" {
		f.note("budget", "The budget and the voice are only shown. No program keeps to them by itself.")
	}
	return f
}

// argv is the whole command, one entry for each argument. No shell sees it.
func (c *CLI) argv() ([]string, error) {
	if _, err := resolve(c.Program); err != nil {
		return nil, err
	}
	at, err := find(c.Program)
	if err != nil {
		return nil, err
	}
	argv := []string{at}
	if agent, ok := agentOf(c.Program); ok {
		if c.Resume {
			argv = append(argv, agent.resume...)
		}
		if c.Model != "" {
			argv = append(argv, "--model", c.Model)
		}
	}
	return append(argv, c.Args...), nil
}

func (d Draft) testCLI() []Case {
	c := d.CLI
	argv, err := c.argv()
	got := "found"
	if err != nil {
		got = err.Error()
	}
	out := []Case{check("Find "+c.Program, "found", got)}
	missing := *c
	missing.Program = c.Program + "-that-is-not-there"
	got = "started something else"
	if _, err := missing.argv(); err != nil {
		got = "says so"
	}
	out = append(out, check("The program is gone one day", "says so", got))
	where := "there"
	if fi, err := os.Stat(d.Project); err != nil || !fi.IsDir() {
		where = "gone"
	}
	out = append(out, check("The folder "+d.Project, "there", where))
	// An argument that a shell would take apart has to arrive in one piece.
	odd := *c
	odd.Args = append(slices.Clone(c.Args), "a b;$(c)")
	got = "in one piece"
	if v, err := odd.argv(); err != nil || len(v) != len(argv)+1 || v[len(v)-1] != "a b;$(c)" {
		got = "taken apart"
	}
	return append(out, check("An argument with spaces and signs", "in one piece", got))
}

// execProgram is replaced in tests.
var execProgram = syscall.Exec

// RunProfile becomes the program of a published profile, in its folder. It only
// comes back with an error.
func (s *Store) RunProfile(name string) error {
	v, err := s.current(KindCLI, name)
	if err != nil {
		return err
	}
	argv, err := v.Draft.CLI.argv()
	if err != nil {
		return err
	}
	if !slices.Equal(argv, v.Grant.Argv) {
		return errors.New("the command is not the one you published. Open Make and publish it again")
	}
	if err := os.Chdir(v.Draft.Project); err != nil {
		return err
	}
	path, err := resolve(argv[0])
	if err != nil {
		return err
	}
	return execProgram(path, argv, append(os.Environ(), "PWD="+v.Draft.Project))
}

// shellLine is a command to copy. Everything that isn't plain is quoted.
func shellLine(argv []string) string {
	out := make([]string, len(argv))
	for i, a := range argv {
		if a != "" && strings.IndexFunc(a, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@,+", r))
		}) < 0 {
			out[i] = a
			continue
		}
		out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(out, " ")
}

// upper begins a sentence.
func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
