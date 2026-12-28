package maker

import (
	"fmt"
	"strings"
)

// describe says in plain words what a yes would allow.
func (p *plan) describe(d Draft, at places) {
	who := "Every agent that Border-line starts"
	if d.Project != "" {
		who += " in " + d.Project
	}
	switch d.Kind {
	case KindSkill:
		p.fact("does", "Gives the agents a text to follow. It allows them nothing that they couldn't do before.")
		p.fact("who", "Every agent that reads "+at.skills+", and those with a link in "+strings.Join(at.linkDirs(), " and ")+". In all projects.")
		p.fact("leaves", "Nothing by itself. The agents send what they read to their makers, as always.")
	case KindMCP:
		m := d.MCP
		p.fact("does", "Lets the agents use "+strings.Join(m.Tools, ", ")+". Whatever else the server offers, now or later, stays hidden.")
		p.fact("who", who)
		if m.URL != "" {
			p.fact("leaves", "What an agent asks goes to "+m.URL+".")
		} else {
			p.fact("runs", shellLine(append([]string{m.Program}, m.Args...)))
			p.fact("leaves", "The program can use the network and your files, like any program that you start.")
		}
		p.keys(m.Pass)
	case KindAPI:
		a := d.API
		size, wait := a.limits()
		p.fact("does", fmt.Sprintf("Lets the agents send %s %s with the inputs below, and see only %s of the answer.", a.Method, strings.TrimSuffix(a.Origin, "/")+a.Path, strings.Join(clean(a.Keep), ", ")))
		p.fact("who", who)
		p.fact("leaves", fmt.Sprintf("What an agent fills in goes to %s and nowhere else. The limits are %d bytes and %d seconds.", hostOf(a.Origin), size, int(wait.Seconds())))
		if a.Key != "" {
			p.keys([]string{a.Key})
		}
	case KindView:
		p.fact("does", "Keeps a page that you open from here. It shows "+strings.Join(d.View.Fields, ", ")+" and nothing else.")
		p.fact("leaves", "Nothing. The page has no scripts, and the box it opens in has no network.")
	case KindCLI:
		p.fact("does", "Keeps a command that you start yourself in a terminal. Nothing starts it for you.")
		p.fact("where", d.Project)
		p.fact("leaves", "Whatever the program sends by itself.")
	}
	if d.Kind == KindMCP || d.Kind == KindAPI {
		if !at.hasApp() {
			p.fact("by_hand", "Border-line isn't set up here, so no agent gets this by itself. The brief says what to do.")
		}
	}
}

func (p *plan) keys(names []string) {
	if names = clean(names); len(names) > 0 {
		p.fact("keys", "It gets the value of "+strings.Join(names, ", ")+" from where the agent was started. Only the name is kept.")
	}
}

// brief is a text to copy, for a program whose settings are not changed here.
// Its commands only work once the tool is in use, so before that there is none.
func (at places) brief(d Draft, used bool) string {
	self := shellLine([]string{at.program, "tool", "serve", d.Key()})
	switch d.Kind {
	case KindSkill:
		return d.renderSkill()
	case KindCLI:
		if !used {
			return ""
		}
		return shellLine([]string{at.program, "tool", "run", d.Name})
	case KindView:
		return ""
	case KindMCP:
		if m := d.MCP; m.URL != "" && m.offered() == nil {
			return "If the server wants a key or a sign-in, share it with Border-line by hand:\n" +
				"borderline mcp add " + d.Name + " " + m.URL + " --bearer NAME_OF_THE_VARIABLE\n" +
				"borderline mcp login " + d.Name + "\n" +
				"Then all of its tools are offered, also those that change things."
		}
	}
	if !used {
		return ""
	}
	return "An MCP server that runs on this computer, called " + d.Name + ". Its command:\n" + self + "\n\n" +
		"Claude Code: claude mcp add " + d.Name + " -- " + self + "\n" +
		"Codex: codex mcp add " + d.Name + " -- " + self + "\n" +
		"Others: add it with the command above, in their own way. Make changes no agent's own settings."
}
