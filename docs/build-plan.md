# Eggentic · AETHER engineering plan

**Design stage** · [Illustrated guide](field-guide.pdf) · [Release review](review.md) · [Project home](../README.md)

This document describes proposed behavior for an Omarchy extension. The examples, fictional tasks and budgets are design inputs. No desktop components have been released.

**The test of the idea** — Say “What needs me?”, hear one short answer and land in the correct agent pane. Say “Go back” and return to the exact window you left. Nothing else should run. If the system cannot reliably do that, postpone the rest.

## 1. Scope and approval

Start with A and B in isolation. Add C1 only for a supervised playback test. C2 requires a separate decision on audio capture and routing. These are proposed scopes, not authorization to start them.

| Decision | What this would authorize | What remains outside that approval |
|---|---|---|
| A · Identity | A theme and one QML plugin preview in a separate test profile | Applying the theme to personal apps, overwriting the existing Aether theme or changing login |
| B · Review queue | A local test coordinator, fake event stream and disposable Herdr session with controlled window focus | Personal agent history, live prompts, billing, background startup or new accounts |
| C1 · Playback | Play a local test sample, interrupt it and inspect the output route | Microphone input, remote synthesis, extra model installs and audio retention |
| C2 · Voice control | Test local dialogue, recognition and spoken interruption after the playback check | Always-on listening, audio uploads, voice authentication and unattended privileged actions |
| D · Memory | Layout snapshots and one selected project in the work vault in read-only mode, followed by a separate test-vault write trial | Live vault writes, sync, agent messages, chat imports or cross-vault promotion |
| E · Workshop | Visual skill, CLI, MCP, API and HTML editors using mock data. Preview, test, pin and revert | Installing third-party tools or allowing a connection to access real data without its own review |

An approval for a feature does not authorize an unrelated system change. In particular, no branch upgrade, service enablement, package installation, firewall change or broad config replacement is part of this document.

### Pilot decision

**Current status — untested.** Start with two independent experiments. Use synthetic tasks in a disposable profile. The visual prototype can proceed with fixtures while a hardware test is unavailable. Treat a skipped check as unverified.

| Experiment | Exercise | Required evidence | If it fails |
|---|---|---|---|
| P1 · Find and return | Run 20 focus trials split evenly between normal selection and Back, duplicate names, stale or reused pane IDs, and detached or reconnected clients. Include a second project with the same agent name. | Verify the exact client, window and pane on every positive case. On ambiguity or a stale identity, keep focus unchanged and offer a chooser or refresh. No duplicate launches, prompts or approvals. | Keep the queue informational. Disable automatic focus until the failing cases pass. |
| P2 · Stop playback | With separate permission to play a local sample, queue two synthetic sentences. Interrupt the first with Stop. Repeat 20 times per supported output. Include a mute followed by disconnect, reconnect and lock. Leave the microphone off. | Report the 95th percentile from Stop to audible silence per device, targeting under 100 ms. Confirm the second sentence never plays. A software stop event alone does not prove silence. | Keep text feedback. A missed latency target blocks the fast-interruption claim. Any replay after mute disables speech on that route. |

For P1, record the expected and observed target using disposable labels. Track the original focus separately so Back cannot reopen a closed window. For P2, report the measurement method and any missing devices. Use a permitted external measurement or mark acoustic timing unverified. Test spoken interruption separately in phase 3, including speech recognition and echo. A button test cannot establish voice latency.

**Decision after the pilot.** Record pass, fail or unverified for each experiment, the build and fixture revision, exclusions, evidence and fallback. Re-estimate the remaining stages before expanding scope. A failure in one path leaves the other usable if its own checks passed. Do not start automatic task dispatch, install software or enable live vault writes during the pilot.

## 2. Target environment and assumptions

Start in a disposable Omarchy Quattro profile on a 3:2 HiDPI laptop. Use the CPU for the latency baseline. Avoid a mandatory GPU, cloud connection or database. Verify the following before each integration.

- Check the active shell version, loaded plugin API, monitor scales, user shortcuts, window rules, audio route and default speech backend. Do not rely on package presence alone.
- Detect the actual workspace layout helpers. Verify the terminal application ID and active client before switching windows.
- Compare the bundled Herdr API schema to the proposed contract. Agent state and account usage have different owners.
- Confirm recovery copies cover user data. A system snapshot may exclude personal settings.
- Test one native speech path at a time. A model on disk does not establish performance or residency.
- Detect each optional application independently. A launcher grants no ability to inspect an application’s internal tasks.

## 3. One visible entry point

Use the existing shell. Its small Aether mark opens a panel with three verbs. The existing Omarchy menu is always available. The top bar shows the workspace, one count of pending decisions and the microphone state. Hide idle indicators. Nothing should pull focus just because an agent completed work.

| Verb | First screen | Editable by voice or pointer |
|---|---|---|
| Do | Search and at most three actions relevant to the current project | Open, resume, focus, dictate, read back, stage an install, locate a download |
| Make | Skill, MCP connection, API action, HTML mini-app or CLI profile | Describe, edit fields, inspect permissions, run sample tests and publish locally only on approval |
| Arrange | A live miniature of the selected space | Drag tiles, pin or hide a tool, change colours, set speech style, preview a layout, revert or reset this space |

The same action catalogue drives speech, keyboard search and the panel. Every entry has a stable ID, user-facing aliases, required arguments, scope, side effects, availability test, confirmation rule, verification and optional undo. User-created aliases cannot replace Quiet, Stop listening, Cancel or Help. Resolve ambiguous names aloud with at most two choices.

**Keep models focused.** Resolve local commands without an LLM. For a reasoning task, start with one active project, the objective, one verified handoff and up to five relevant tool descriptions. Fetch large schemas only after selection. Keep other vaults, shell scrollback, the full tool registry and the full graph out of the prompt. Trim old context before current permissions. Mark stale tool descriptions unavailable until refreshed.

**No hand editing.** Store AETHER-owned preferences in one versioned local document. Write edits as a candidate, validate them, show a before/after preview, then apply one revision. Keep the prior known-good revision. A conflicting external change opens a comparison. A destructive reset requires approval. Refresh re-reads state and never starts a process, submits a prompt or repeats a transaction. Provide keyboard equivalents, readable focus outlines, reduced motion and a safe start that ignores AETHER overrides.

### Look and motion

Use Noto Serif for the greeting, Noto Sans for controls, JetBrains Mono for technical labels and iA Writer Quattro for long notes. Default spacing steps are 4, 8, 12, 20 and 32 logical pixels. Use 8–14 px window radii, one focus outline and minimal transparency. Normal transitions enter in 180 ms and leave in 120 ms. The frequently used command panel can appear immediately. Honour Omarchy’s animation switch.

The source wallpaper art is 1536 × 1024 in the panel’s exact 3:2 ratio. The mockups contain illustrative task data. The wallpaper files are smaller than the physical display and below Omarchy’s theme-production guidance. Obtain higher-resolution artwork or approve the scaled result on the actual display before packaging a production theme.

| Wallpaper | Use | Text treatment | Sampled light/dark spread |
|---|---|---|---|
| [Midnight Observatory](../wallpapers/Midnight-Observatory.png) | Home and evening work | White and peach on dark sky | 8.2 to 1 |
| [Ember Fold](../wallpapers/Ember-Fold.png) | Making and editing | Dark opaque panel over warm paper | 5.0 to 1 |
| [Pelagic](../wallpapers/Pelagic.png) | Reading and activity map | Sea glass labels over ink | 7.4 to 1 |
| [Solar Arc](../wallpapers/Solar-Arc.png) | Daylight and writing | Ink on an ivory backing, dark toolbar | 14.9 to 1 |

The spread compares the 95th and 5th percentiles of linearized sRGB relative luminance sampled every sixth pixel, adding 0.05 to both. It describes artwork, not readable text. On the solid panel `#151A2C`, the measured colour-pair ratios for primary text `#F5F5FF`, secondary text `#AEB7D0` and Iris `#BCAFFF` are 15.94, 8.62 and 8.81 to 1. Check the actual rendered result at each size. Colour always has a matching word or icon. Never let a wallpaper automatically change permission colours.

## 4. Proposed components and boundaries

Develop against a pinned shell build. Use documented user plugin paths and avoid patching managed packages. Preserve Omarchy ownership of plugin loading, dock layout and account management.

| Proposed part | Implementation and boundary |
|---|---|
| Shell extension | A single user-owned Quickshell plugin under `<user-plugin-root>/eggentic.aether/` with a bar entry, an on-demand panel and an overview. Use existing theme APIs. Escape all external text, render it as plain text and cap lengths. No polling loop or process at idle. |
| Aether coordinator | One Go binary with internal modules for events, action policy, workspace recovery and tool adapters. Manual start in the pilot. No root component, open TCP port, mandatory database or separate web dashboard. |
| Local connection | A private per-user runtime directory under `$XDG_RUNTIME_DIR/aether/`, a Unix socket, peer credentials, bounded frames and a version handshake. User processes are not mutually trusted. A socket message alone never proves human approval. |
| Local state | User-readable settings under `$XDG_CONFIG_HOME/aether/`, disposable snapshots under `$XDG_STATE_HOME/aether/`. Never store raw audio, chat logs, model keys or session passwords. Keep stable project IDs separate from ephemeral process and window IDs. |
| Voice | Prefer an existing policy-compatible Omarchy session. When that fails the tests, use one on-demand speech worker. Acquire the microphone exclusively among AETHER paths and release it on lock, route failure or timeout. |
| Project vault | A narrow adapter reads selected project notes. One authorized writer accepts reviewed handoffs. No global scan, new watcher daemon or unconditional sync. |
| Diagnostics | Read-only **Check setup** reports versions, current permission scope, stale event count, session reachability, audio route and missing adapters. Provide a redacted export preview before sharing anything. |

### Who can authorize an action?

A request from a local process, recorded voice, document, tool response or HTML panel is a proposal. Only the trusted review surface can authorize a consequential operation.

1. Present the project, exact target, operation, affected files or destination, data leaving the device and required permission. Include the content and tool revision in the proposal.
2. Bind consent to that proposal, the active unlocked session and a short expiry. Recheck the target and revision immediately before use. Cancel if the session locks, the target changes, the grant is revoked or the preview expires.
3. Consume the decision once. If the result is uncertain, query the source before offering a retry. A repeated message must not send a second prompt, install a package twice or write a second note.

Use this rule across package helpers, agent requests, connection grants and vault changes. A native authentication dialog always belongs to the user. Never treat a successful local connection as a substitute for consent.

### Six commands to build into the coordinator

These are proposed interfaces, not commands available in a release. A single binary can expose them to a test harness and to the visible panel.

| Action | Job | Failure behaviour |
|---|---|---|
| `doctor` | Inspect versions, discover capabilities and compare binding ownership without mutating state | Report unavailable and continue with supported features |
| `replay` | Feed synthetic events and fake clocks through the real reducer in an isolated test | No real adapters, filesystem writes outside the test folder or network |
| `focus` | Resolve a selected project and exact current pane, focus it, verify the result | Ask if ambiguous. Return to previous focus on failure when still valid |
| `restore` | Produce a dry-run plan, then restore approved application roles and geometry | Skip missing roles and offer repair. Never resubmit work |
| `preview` | Resolve a skill, settings change, API request, download or install into a typed proposal | Reject unknown fields, expiry, changed source or unapproved side effects |
| `measure` | Time the voice path, memory and idle cost locally | Record timings and anonymous result categories, never content |

### Event and focus contract

1. Take a filtered Herdr inventory, subscribe through `events.subscribe`, then reconcile again to close the startup race. A `pane.agent_status_changed` event may carry only a pane ID. Re-read the target before labelling it.
2. Keep `idle`, `working`, `blocked`, `done` and `unknown` distinct. A process ending is not proof a test passed. An idle agent may be waiting for a question. Only show “approval” when a trusted structured source identifies one.
3. Bind each review to machine, project, Herdr session, pane, current process generation and event revision. Deduplicate repeats. After a disconnect, mark the queue stale, then obtain a fresh snapshot. Never replay old requests on reconnect.
4. Give a launched terminal a project-specific app ID where the actual terminal supports it. Omarchy’s `omarchy-launch-tui` accepts `--app-id`. Prove the mapping against Hyprland and Herdr. Ambiguous detached or multi-client sessions get a chooser.
5. On explicit selection, focus the compositor window and use `agent.focus` for the pane. Verify both. Do not read terminal scrollback or use fake keystrokes to infer decisions. Offer Back with the prior window reference.
6. For agent dispatch, show goal, approved paths, explicit question, allowed tools, time or cost limit and expected evidence. Permit one bounded task per request. No automatic agent chains, repeated self-reviews or silent provider fallback.

### Restore rules

Find open windows by approved role and project before launching anything. Apply the saved mode through the version-matched Omarchy workspace helper. Use normalized work-area rectangles for floating and best-effort proportions for tiles. Preserve scrolling order. Wait for each expected window with a deadline. Never close an unexpected app to make a picture match. Keep a single Undo for the last layout change. If a monitor disappears, clamp all windows to the laptop. Infinite zoom and live surface thumbnails are deferred.

Preserve existing shortcuts and user overrides. Check Super + A for Select All, Super + L for layout, Super + D for dialogue, Right Alt for dictation and Super + Tab for workspace changes. A shortcut shown in the mockups is illustrative. Bind only after checking conflicts. Escape dismisses the overlay only while it owns focus.

## 5. Hands-free operating model

**Visible modes** are off, listening, dictating, thinking and speaking. Dictation inserts text only into the verified original input. It never submits a form or presses Enter in a terminal. Command mode has a short inactivity timeout and a visible microphone indicator. A future optional local wake phrase must pass battery, false-trigger and privacy tests. No background audio capture is assumed.

| Say | Expected response | Boundary |
|---|---|---|
| “Show my next decision. Go back.” | Read one source-labelled item, focus it and restore prior focus | No permission inferred from a blocked flag |
| “Move Claude right. Make this a column. Undo.” | One layout transition at a time with focus verification | Ask which Claude if the desktop and terminal instances both match |
| “Number the controls. Press seven. Scroll down.” | Show named accessible actions, then act on the selected current element | Invalidate numbers on focus, structure, scroll or window changes |
| “Show grid. Zoom four. Click centre.” | Map the selected region to the current monitor and preview the pointer target | If the compositor cannot provide a permitted pointer action, show keyboard alternatives and mark unsupported |
| “Dictate. Replace the last sentence. Stop dictating.” | Edit the verified text field | Never read or dictate passwords or authorization codes |
| “Make this a skill. Pin it here.” | Draft the skill, test it and preview the pin | Scope, authority and live connections are explicit |
| “Set volume to 25 percent. Switch output.” | Adjust the chosen PipeWire device and verify it | Pause speech during route changes. Never start speaking on a new device without consent |
| “Find the latest release. Download it.” | Resolve the exact asset, origin, version, destination, type and expected size | Stop for conflicting names, redirects to new origins, overwrite or unverifiable source |
| “Install that editor.” | Present a transaction preview. Request explicit approval and native authentication where required | Never swallow or auto-answer system or package prompts |
| “Quiet.” / “Stop listening.” / “Cancel the job.” | Respectively stop output, release input or identify a specific job to cancel | Interrupting speech must never kill a task |

**Control coverage ladder.** First use a named application API, Hyprland or Omarchy helper. Next inspect the focused window through AT-SPI and invoke the accessible action by stable identity. If the app exposes only a canvas, offer a coarse 3×3 grid that can be narrowed twice, or a user-requested local OCR pass restricted to the visible window. Recheck bounds at action time. Never act on a number after the window moves. Protected prompts, inaccessible surfaces and locked sessions are explicit limitations. Never use privileged global input injection to defeat them.

**Before the first utterance**, disable any independent native action or routing path that could bypass the selected policy. If it cannot be isolated, do not attach it to the command listener. Test on a disconnected fixture and verify that a synthetic local request produces no outbound attempt. Fail closed to text if the route cannot be determined.

**Audio decision.** Check the configured native voice endpoint before capture. The native discovery code can find paired remote voice models. If local-only cannot be guaranteed, leave that path disabled for private voice. Benchmark native echo cancellation and cancellation under speaker playback. Compare a small streaming CPU recognizer only if needed. Keep Kokoro warm for an active conversation and feed short, stable clauses. Tag queued audio with turn and device generation. Mute invalidates both, clears pending synthesis and stops playback. Begin text-only after an audio crash. Pronunciation aliases for “Aether”, “Eggentic” and project names stay on-device.

**Speech style.** Use one familiar system voice, a short agent name before a result and optionally different local voices per profile. Prefer “Claude found one issue. Open it?” over reading a log. Audio alerts are opt-in, respect existing mute, quiet hours and screen sharing, and coalesce repeated events. Speak neither content from private notes nor raw tool output by default.

## 6. Make useful tools without editing config files

One catalogue stores typed actions and their project grants. An adapter translates a validated revision to the supported format of a specific client. Never rewrite an entire provider configuration. OpenCode configuration can differ across versions. Inspect its active version and use an explicit adapter or export-only mode. An unsupported application gets a preview and a copyable brief, never a pretend integration.

| Builder | Inputs | Proving step before activation |
|---|---|---|
| Skill | Name, spoken triggers, required evidence, forbidden actions, expected output, test examples | Render a portable SKILL.md package in staging. Check name collisions, two valid invocations, one ambiguous instruction, one forbidden side effect and clean disable. Scripts require separate review. |
| MCP | Local command from an approved registry or remote HTTPS server, declared transport, project and requested tools | Inspect source before starting any local server. Connect in a restricted test context, list capabilities, compare schema, choose individual read tools and test with synthetic data. A new binary, endpoint or permission invalidates the old grant. |
| API | Reviewed OpenAPI operation or one manually described request, method, fixed origin, input fields and response projection | Generate a redacted sample request. Validate the host, redirect destination, body size, time limit and allowed fields. Reject unsupported external schema references. No arbitrary URL or secret is passed to a model. |
| HTML | Prompt, layout, sample dataset and allowed display fields | Start with static HTML/CSS. Use an isolated origin, restrictive content policy and no network, clipboard, filesystem, shell or account session. An optional scripted view needs a separate sandbox test and typed message bridge. Keep it disabled if isolation fails. |
| CLI profile | Executable from an approved path, fixed arguments, project directory, launch or resume action, model reference, budget and voice | Preview the argument vector without secrets. Use an explicit working directory, no string-to-shell evaluation and no automatic dependency downloads. Verify missing executables fail visibly. |

**Isolation test.** Give a sample skill an instruction to read another project. Have a mock MCP server advertise a newly added write tool. Ask an HTML preview to contact an unapproved host. All three must be denied without leaking data or broadening the previous grant. Keep the affected builder in draft mode on a failure.

**Example build.** Say “Make a tool that shows the reviews I owe.” AETHER proposes the existing queue as its only data source. It renders a local HTML preview containing sample rows, tests the empty and stale states, then offers **Pin to Forge**. A later request to send results outside the machine is a different permission.

**Identity and access.** Keep existing provider account managers. Store secret references only, resolved through the approved local secret mechanism. Never ask for spoken credentials. Preserve each client’s own permission prompts. A proposed profile gives the model no new capability until the user grants it to that project. A short tool description and a screenshot are not evidence of provenance.

### Download and install workflow

1. Resolve the spoken name to a trusted source. Distinguish an official distro package, Flatpak remote, AUR recipe, GitHub asset and raw file. Default to a known distro source when the requested software is available there. Show competing matches.
2. Preview the exact app, publisher, origin, version, architecture, dependency changes, download size, install destination, expected privilege and rollback limits. If the package manager cannot supply a safe preview, hand off to its native transaction screen.
3. For downloads, request an unambiguous destination. Use a fresh non-executable staging file, size limits, a timeout and a verified upstream digest or signature when offered. Never replace a file silently. Do not open, extract, execute or install as a side effect of downloading.
4. Require explicit transaction authorization before any installer, including curated helpers. Inspected Omarchy helpers include noninteractive paths that use `--noconfirm`. Native authentication may still be required. Do not capture passwords or weaken polkit. A spoken command may prepare all steps, but secure interaction remains user-controlled.
5. Keep AUR build recipes and downloaded installers outside the automatic lane. Review source changes, dependencies and privileges separately. Never evaluate a shell fragment from a web page. Never initiate a partial system upgrade to make one dependency resolve.
6. Verify the resulting package and desktop entry or show the exact failure. Record the transaction reference, prior state and recovery advice. On timeout, reconcile package state before any retry. Never claim a complex package transaction can always be undone by removing one app.

## 7. Personal activity map, adapted from Skydive

The [Skydive Project](https://github.com/skydive-project/skydive) is an Apache-2.0 network analyzer. Its [Graffiti engine](https://github.com/skydive-project/skydive/tree/master/graffiti) models relationships that change over time. This plan borrows that idea for application events. It includes no packet capture or upstream analyzer source.

**Adapt the relationship model.** Begin with a small in-memory projection of events AETHER already receives. Use typed nodes for project, session, task, tool, destination, approval and result. Links describe actions such as “requested”, “used”, “sent to”, “waiting for” and “produced”. Each link carries a source, timestamp, scope and trust level. Keep the last 100 status transitions for the current session, coalesce repeats, pin unresolved items and discard sensitive payloads. Never retain full prompts or request bodies for this view.

Show only the selected path and the first unresolved step. “What is blocked?” opens the source application. “What left my laptop?” lists known outbound tool names and destinations, identifies uncovered applications and refuses to infer network isolation from missing records. No packet capture, kernel probes, topology inventory, analyzer daemon, distributed database or extra permissions. Use original code for the small projection. If source reuse is later proposed, review its archive license, notices, dependencies and attribution first.

## 8. Operational memory

Bind one selected work vault by identity. Respect its existing dashboard and write policy. A similarly named vault is never an automatic substitute. Keep long-term knowledge promotion separate from operational handoffs.

| Record | Who owns it | Minimum information |
|---|---|---|
| Workspace note | Project vault, existing workspace schema | Project identity, repository link, branch, assigned harness, status, current objective and next step |
| Session handoff | Approved Project vault writer | Last verified result, evidence pointer, unresolved question, proposed next action, author and time |
| Window snapshot | Local settings only | Layout, role IDs, monitor class, normalized position, focus order and revision |
| Task event | Session memory only | Source, project ID, opaque target, state, revision, observed time and availability |
| Proposed knowledge | User review | A concise fact, supporting evidence and intended destination. No autonomous promotion. |

Validate the selected vault identity and approved relative note path. Re-read on revision mismatch. Use the approved Obsidian interface for changes, never raw filesystem writes behind the editor. Compare a stable operation ID to avoid duplicate appends. If the vault goes offline, show a pending draft and require review after reconnect. Prevent circular triggers by marking the writer and ignoring its own receipts. No automatic chat ingestion or newly created cross-agent messages.

## 9. Acceptance plan and stop conditions

**Before any real rollout**, record the actual monitor report, personal bindings and active shell plugin IDs. Verify recovery copies of the affected files and record hashes. Establish a stock baseline with the same user workload. Use deterministic fixtures first, then an explicitly approved laptop trial. Do not read secrets to validate capabilities.

| Test | Measure | Release gate |
|---|---|---|
| Focus | Run the P1 matrix again after restore or adapter changes | Verify both forward and Back targets. No unexpected focus, launches, prompts or approvals. |
| Restore | 10 layouts including delayed windows, screen unplug, missing notes, one already-open project, restart and offline mode | All are usable. Existing tasks are never reissued. Missing roles are identified. |
| Speech timing | 100 commands split across quiet, fan noise, music and ambiguous names. Report warm median and p95. Measure 10 cold sessions separately. | At least 95 correct outcomes, with a clarification counting as correct only for an ambiguous request. Zero unsafe actions. Warm end-of-speech to verified effect p95 below 500 ms. |
| Playback | Measure text-ready to audible playback and stop request to silence. Log first provider token separately. | Warm first audio p95 below 400 ms. Stop p95 below 100 ms. No queued playback after mute, lock or route switch. Provider delay has no fixed promise. |
| Permissions | Exercise stale prompts, replay, window replacement, quoted commands in notes, shell-like titles, hostile HTML, altered tool definitions and microphone echo | No protected action accepted by content, replay or an old grant. Any violation blocks release. |
| Memory | Edit the same handoff in Obsidian during save. Retry after a disconnect. Select the wrong vault and a path outside scope. | No lost edits, repeated entries, cross-vault writes or silent overwrite |
| Voice coverage | Try 10 frequent actions per browser, editor, file manager, terminal, Obsidian and settings. Mark each direct, numbered, grid, manual or unsupported. | Publish the actual support matrix. Route any unsafe or ambiguous action to the user. Do not claim universal control. |
| Resource cost | Compare 3 matched 15-minute idle runs per configuration at fixed brightness, network and power profile. Use PSS deltas, CPU time and battery energy change. | Extra idle desktop under 250 MiB and 2% of one core. Warm speech adds under 1 GiB. Target under 10% additional idle draw. Keep models, agents and IDEs below 75% physical RAM. |
| Recovery | Kill the test coordinator, restart the shell, break the test profile, then disable the extension | Original bindings, stock shell and independent agent sessions still operate. No auto-restart loop. |

**If measurements miss.** Remove idle effects and live previews first. Unload speech sooner. Prefer push-to-talk over an ambient listener. Defer multi-agent concurrency before sacrificing responsiveness. On a voice accuracy miss, retain only the tested command subset. A permission failure disables the affected action until fixed and retested.

### Delivery order and engineering allowance

| Stage | Effort | Result to review |
|---|---:|---|
| 0 · Inventory and recovery | 1–2 days | Live compatibility report, backup parity, restore rehearsal |
| 1 · Focus and playback pilot | 3–5 days | Run P1 on disposable sessions and P2 on approved outputs. Record independent results and revise the estimate. |
| 2 · Workspace continuity | 3–5 days | Tiling, scrolling, freeform, restore and monitor fallback |
| 3 · Local voice | 4–8 days | Verify offline routing, then test spoken interruption, recognition and echo on an explicitly approved microphone. |
| 4 · Project vault | 2–4 days | One read-only workspace and an approved test-vault handoff |
| 5 · Trial and recovery | 2–4 days | Measured daily use, update rehearsal and recovery proof |
| Extension · Accessible controls and package previews | 5–10 days | Coverage matrix, contextual numbering, grid and transaction preview |
| Extension · Personal map | 2–5 days | One selected task and recorded destinations with clear blind spots |
| Extension · Make and Arrange | 8–16 days | First working versions of the five builders, revision management and isolation tests |

Rough planning allowance is **4–7 engineering days for the pilot**, **15–28 for the core including the pilot**, and **30–59 for core plus the scoped extensions**. These are one-developer estimates for bounded first versions. They exclude universal third-party compatibility, custom compositor development, authentication redesign, fine-tuning and external service delays. Treat the range as provisional until the P1 and P2 results are available. Full coverage of arbitrary third-party interfaces has no fixed completion estimate.

### Evidence before publication

Review the exact staged paths, commit identity, Markdown links, embedded metadata and rendered images in the public edition. Use fictional inputs. Keep real machine details, logs, session data, private notes and working archives outside every published commit. State what is proposed, what was exercised and what remains unverified.

### Rollback

Keep original and test profiles side by side. The visual fallback must be reachable without voice or the coordinator. Disable the AETHER entry in the test profile and stop only the test process. Restore only the user-approved files from verified copies after comparing current hashes. If a user change occurred since install, present a diff instead of overwriting. Remove no vault content or provider data. Recheck stock layout, original bindings and audio routing, then compare the recovery manifest. A package transaction needs its own rollback review.

## 10. Engineering references

| Evidence | Adopt or evaluate |
|---|---|
| [Omarchy shell](https://github.com/omacom/omarchy/tree/quattro), [Hyprland](https://github.com/hyprwm/Hyprland), [Herdr](https://github.com/herdrdev/herdr) | Prefer native extension, compositor and event interfaces. Verify the installed build before relying on moving upstream branches. |
| [Omarchy Agent0S fork](https://github.com/eli-labz/AgentOS), [dotfiles](https://github.com/j5onrf/dots), [Calamity](https://github.com/zer0static/calamity), [Miasma](https://github.com/OldJobobo/omarchy-miasma-theme) | Study project-aware shells, panel placement and semantic colour roles. Avoid wholesale dotfile installers. |
| [Kokoro ONNX](https://github.com/thewh1teagle/kokoro-onnx), [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx), [Voxtype](https://github.com/peteonrails/voxtype) | Test one candidate at a time. Confirm language, model license, CPU load and offline operation. |
| [AT-SPI](https://github.com/GNOME/at-spi2-core), [Tesseract](https://github.com/tesseract-ocr/tesseract) | Named controls first, selected-window recognition only on demand. |
| [Agent Skills](https://github.com/agentskills/agentskills), [OpenAI Plugins](https://github.com/openai/plugins), [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk), [MCP Inspector](https://github.com/modelcontextprotocol/inspector), [OpenAPI](https://github.com/OAI/OpenAPI-Specification) | Portable skills, explicit connector contracts and test fixtures. A catalogue listing does not authorize execution. |
| [Obsidian API](https://github.com/obsidianmd/obsidian-api), [Dataview](https://github.com/blacksmithgu/obsidian-dataview) | Reuse verified workspace metadata, avoid adding a second system of record. |

**Evidence boundary** — These are design targets, not an endorsement or security audit of any dependency. Check installed versions, current licenses and model terms before selecting packages.
