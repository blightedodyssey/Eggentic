# Make

[Project home](../README.md) · [Engineering plan](build-plan.md)

The **Make** tab builds five kinds of small tools without editing a file. Each one is a draft first. It is checked, tried with made-up data and shown with everything it would change. It is only used after a yes in the panel, and every earlier version can be put back.

| Kind | What a yes puts where | How it is tried |
| --- | --- | --- |
| Skill | `~/.agents/skills/NAME/SKILL.md`, with a link in `~/.claude/skills`, and in `~/.hermes/skills` if Hermes is there | The sentences you give: which start it, which make it ask, which it refuses |
| MCP connection | An entry in Border-line's `~/.config/borderline/mcp.json` that starts `borderline-panel tool serve mcp/NAME` | **Look at what it offers** starts the server once in a closed box and calls what only reads |
| API action | An entry that starts `borderline-panel tool serve api/NAME` | A made-up answer, a redirect, a long answer, no answer. Nothing is sent |
| HTML view | Nothing outside of Make. **Open** shows it | Your rows, no rows, old rows and rows with hostile text |
| CLI profile | Nothing outside of Make. You start it with `borderline-panel tool run NAME` | The program and the folder are there, and arguments arrive in one piece |

Claude Code and Codex get a connection or an action when Border-line starts them. Antigravity has only settings of its own: it gets one that is for all projects and needs no key, after a yes to `borderline mcp update`, and no other. A project is the git project around the folder you name. Before Make adds one, it asks Claude Code and Codex whether they have a server with that name themselves, as Border-line does, because the same name twice can keep Codex from starting. To answer, Claude Code can start its own server of that name for a moment, as `claude mcp get` always does. Your home folder as a whole is not taken as a project.

Where Border-line isn't set up, Make changes nothing for a connection or an action and shows the command to add by hand.

## What keeps a yes a yes

- The panel starts `borderline-panel make --panel` itself and speaks `borderline.make.v1`, one JSON line for each request, on that pipe. The program ends with the tab, or when what it does then is finished, which takes 40 seconds at most. The service's socket stays read-only and knows nothing of Make.
- A yes needs a program that was started by Quickshell from a system folder, an unlocked screen (`hyprctl -j locked`), and the digest of the one preview that is open. It is used once, within five minutes, and only if everything worked out again is the same.
- This is no wall against a program that already runs as you. It could write the same files, put itself behind a shell of its own, or write a yes into the open pipe through `/proc` while the tab is on show. It keeps an agent from publishing a tool by just running the command. What holds an agent back from the rest is its own question before a command.

## What a published tool can do

- **All of them:** what looks like a password or key is not even saved in a draft. For the arguments of a program Make has the same rules as Border-line. It knows the usual forms, not all.
- **Skill:** a text. Make refuses the usual ways to name places outside of the project, commands that run while it loads, and characters that don't show. It can't judge what a text means, so read it. Every skill ends with the rule that it is not a yes.
- **MCP connection:** agents talk to a gate, not to the server. Only the chosen tools pass, and only as long as their name, description and inputs are what you saw. The preview shows all that the agents are told about them. The program and the files it is started with are pinned by their SHA-256. What a program loads beyond those is not, and neither are databases and logs, because they change in use. An interpreter such as Python has to be given the full path of its file first. A tool that doesn't call itself read-only can't be chosen. In use, the server runs as you and outside of any box, as every MCP server does. For a server at an address, a look only asks for its list, and one that wants a key stays a draft with a text to copy.
- **API action:** one method, one host over https and one path. The preview shows what the agents are told. A host with letters of another alphabet is refused, because it can look just like a known one. It sends only the named inputs, follows no redirect to another host, and passes on only the named parts of the answer. Only the name of a key is kept. Its value comes from the variable of that name where the agent was started, and is taken out of every answer and error.
- **HTML view:** no scripts, no addresses, and a rule in the page that lets it load nothing. It opens in Chrome, Chromium, Brave or Edge, in a bubblewrap box without a network, your files or your browser profile. Views with scripts are not offered.
- **CLI profile:** a program, its arguments and a folder, without a shell in between. Agents take only a model and "go on with the last conversation", because other options could let them act without asking. That also holds for a link to an agent, but not for a script that starts one. The path is bound and not the content, because agents update themselves.

## Files

`$XDG_DATA_HOME/borderline-make/` holds `make.json` (drafts and the last versions), `make.before.json` (the state before the last change), `kept/` (files that a change replaced), `servers/` (where a connected program works) and `views/`. All are only for you to read.

`borderline-panel make` runs the 18 isolation cases without a panel.
