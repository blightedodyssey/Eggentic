# Eggentic · Session handoff

**Start here after a reset.** The project is at the design stage. The last design revision is [0dfbd2d](https://github.com/blightedodyssey/Eggentic/commit/0dfbd2da97e62dc95d62593ce0f7c76b442e7a4e) on [master](https://github.com/blightedodyssey/Eggentic/tree/master). It incorporates the retrospective. This handoff follows it. Check for newer work before relying on this snapshot.

There is no installer, running AETHER service or verified audio benchmark. The screenshots show sample data. The current authorization covered the plan, publication and handoff. Check the user's next instruction for implementation scope.

## Immediate next steps

1. **Orient.** At the repository root, run `git status -sb`, `git log -3 --oneline` and `git remote get-url origin`. Confirm the intended repository and compare with remote master. Preserve unrelated work. Read the [pilot decision](docs/build-plan.md#pilot-decision) and [review decisions](docs/review.md#decisions-adopted-in-the-plan).
2. **Confirm scope.** If the user has not authorized implementation, offer the isolated A + B pilot. Keep C1 playback independent. C2 microphone capture, live integrations, installs, service startup and vault writes are outside that pilot.
3. **Baseline before edits.** Once authorized, work on a small branch from verified master. Check the active Omarchy profile, display scale, binding ownership, terminal app IDs and installed Herdr schema. If the compositor is inaccessible, run only fixtures and mark live verification pending. Verify a disposable profile can be restored before connecting a live adapter.
4. **Build the first end-to-end case.** Start with a synthetic blocked event, two agent panes and a prior window. Resolve the current client, window and pane. Focus only on deliberate selection. Verify Back. Replay a stale ID after reconnect and prove it cannot launch, approve or submit anything. Run the 20-case P1 matrix before enabling focus.
5. **Test playback separately.** With C1 permission, play two queued local sentences and interrupt the first. Run 20 trials per output. Keep the microphone off. Verify silence through mute, lock and reconnection. If acoustic timing cannot be measured, record it as unverified. Do not report button timing as spoken interruption latency.

## Return with evidence

Report expected versus observed targets, failed cases, per-output stop latency, skipped checks and the rollback result. If targeting is unreliable, keep the queue informational. If playback is unsafe, keep feedback in text. Re-estimate before adding workspace restoration or broader controls.

## Decisions to retain

- Eggentic is the project. AETHER is the proposed interface. Keep one panel with Do, Make and Arrange.
- A blocked event is not approval. Apply the [authorization contract](docs/build-plan.md#who-can-authorize-an-action) even when an installer needs no password.
- The activity map borrows the relationship model of Skydive Project. No network analyzer or packet capture is required.
- Keep the public repository free of machine inventory, private paths, vault contents, transcripts and real task data. Consult the [public release check](docs/build-plan.md#evidence-before-publication) before publishing.
- For visual work, open the [field guide](docs/field-guide.pdf) at pages 3–6 and 14–16. For the pilot and approval sequence, see pages 21–23.
