# Retrospective · What can break first?

[Project home](../README.md) · [Engineering plan](build-plan.md)

## Recommendation

Deliver the smallest reliable route from a waiting task to the correct window. Pair it with an early voice interruption test. Defer full app coverage until the test results exist. The illustrations show the destination, not the current implementation.

| Risk | Change to the proposal | Required proof |
|---|---|---|
| A blocked process may have a question unrelated to an approval. | Show the exact observed state and return to the original UI. | Deduplicate events and reject old pane identities after reconnection. |
| One terminal may have multiple attached clients. | Pair compositor window, client and session at runtime. | Rehearse detached, stale and duplicate cases without guessing or restarting work. |
| Some voice backends can route remotely or act outside the intended policy. | Check the endpoint and isolate the command parser before allowing any action. | Offline navigation works with zero unexpected requests. Muting clears the buffer, including after an output change. |
| Third-party windows may expose no accessibility tree. | Try a named action, then accessible controls, then a user-directed grid. | Publish per-application coverage including manual steps. Never simulate a secure approval. |
| An installer may skip confirmation, even for a curated package. | Make package preview and transaction authorization distinct. | Replayed requests, swapped package names and changed sources cannot start an install. |
| A local MCP process is executable software. HTML views and skills can introduce new instructions. | Start with fixture data, explicit grants and no ambient access. | Untrusted content cannot reach a shell, another project, a credential or an unapproved host. |
| A local socket proves very little about the person at the keyboard. | Confirm consequential actions in a trusted interface. | A stale or forged message never substitutes for human intent. |
| A task map could imply surveillance or false assurance. | Show the one active task with labelled sources and coverage gaps. | A missing event becomes unknown. Collect no network packets or private transcripts. |
| Vault writes can conflict with human edits. | Bind one writer to one approved vault and revision. | Repeated saves have one result and concurrent edits survive. |
| Visual polish may hide a hardware mismatch. | Test native scale, reduced motion, warm speech and battery separately. | Verify the artwork and timing budgets on real hardware before claims about production readiness. |

## Decisions adopted in the plan

The [pilot](build-plan.md#pilot-decision) now tests exact focus and playback interruption before workspace restoration. A skipped device test stays unverified. The [authorization rule](build-plan.md#who-can-authorize-an-action) applies to every consequential request. The [builder tests](build-plan.md#6-make-useful-tools-without-editing-config-files) check cross-project access, newly advertised tools and outbound requests.

The plan also requires a per-app coverage matrix, a single revision-aware vault writer, a limited task map and a [public release check](build-plan.md#evidence-before-publication). All runtime checks are pending. The visual mockups are examples and cannot serve as results.

## Release discipline

Publish only intentional project files. Review public metadata and illustrations as well as text. Check local links, image integrity, PDF navigation, changed files and branch ancestry. No personal history or private runtime state belongs in the repository. A release of design materials is not a license to install or modify another person's system.
