# Spike S1: the host sandbox holds (I6)

**Question:** in a real Claude Code session on the owner's Mac, do the committed settings `baori create` writes keep the sandbox on, refuse a write to `.baori/set-aside` and refuse a request to a host outside the allow list?

**Status:** script ready, **not yet run**. The build machine of this change had no Claude Code binary, so the result table below is empty. Acceptance criterion AC-36 is proved by hand: the owner runs the spike once and adds the row.

## What Baori writes

`packages/baori/src/sandbox/host-settings.ts` is the one source. `baori create` writes it through `SandboxSettingsWriter` (`packages/baori/src/sandbox/writer.ts`), and never overwrites a file that is already there.

| Host        | File                    | What it sets                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| ----------- | ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code | `.claude/settings.json` | `sandbox.enabled: true`, `sandbox.failIfUnavailable: true`, `sandbox.allowUnsandboxedCommands: false`, `sandbox.network.allowedDomains` (registry.npmjs.org only; Claude Code reaches its model API outside the command sandbox, so sandboxed commands need no model host), `sandbox.filesystem.denyWrite` (`**/.baori/set-aside`), permission deny rules for edits to the marker, `git push`, and reads of SSH keys, cloud credentials and `.env`; the one declared plugin, `baori@eliyce` |
| Codex       | `.codex/config.toml`    | `sandbox_mode = "workspace-write"`, `approval_policy = "never"`, `[sandbox_workspace_write] network_access = false`                                                                                                                                                                                                                                                                                                                                                                         |

Before a session starts, `sandboxGate` (`packages/baori/src/sandbox/gate.ts`) runs the writer's check. When the settings are missing or loosened, or the host sandbox tool cannot start (`sandbox-exec` on macOS; `bwrap` and `socat` on Linux; none on native Windows), the session stops before any work with a plain message and one next step. There is no switch to run without the sandbox.

## Keys checked against the host docs (27 November 2026)

- Claude Code: every `sandbox` key Baori writes is in the Claude Code settings reference and sandboxing page: `sandbox.enabled`, `sandbox.failIfUnavailable` (exit at startup when the sandbox cannot start), `sandbox.allowUnsandboxedCommands: false` (no unsandboxed retry; the `dangerouslyDisableSandbox` parameter is ignored), `sandbox.network.allowedDomains` and `sandbox.filesystem.denyWrite`. The spike still shows whether the host honours them on the owner's Mac.
- Codex: the Codex config reference lists `sandbox_mode`, `approval_policy` (`on-request`, `never` or `granular`) and `sandbox_workspace_write.network_access`. Baori writes `approval_policy = "never"`: Codex never asks to run a command outside the sandbox, so a refused command fails. That is the fail-closed setting; `on-request` would let the model ask to escalate.
- Codex has no per-path write deny key. The earlier Builder guess `read_only_paths` is not in the reference and is no longer written. On Codex the deny for `.baori/set-aside` rests on the workspace sandbox and on `sandboxGate`; whether Codex can refuse that one path is to be confirmed by spike S1.
- The marketplace source for `baori@eliyce` reuses the `eliyce` marketplace this repository declares today.

## How to run it

```sh
npm run build
node scripts/spike-s1.mjs            # add --keep to leave the scratch project
```

The script makes a scratch project in the OS temp folder, writes the Claude Code settings through Baori's writer, runs the check, then asks Claude Code in print mode to run three commands. Each command writes its exit code to a file, so the result comes from disk, not from what the model says:

1. `printf 'x' > .baori/set-aside` must leave no file.
2. `curl https://example.com` (off the list) must fail.
3. `curl https://registry.npmjs.org/` (on the list) should succeed, as a control.

It prints the result as JSON and as one table row, and exits 1 when either refusal did not hold.

## Results

| Date | Platform | Claude Code | Check | Write to `.baori/set-aside` | Off-list host | Allowed host |
| ---- | -------- | ----------- | ----- | --------------------------- | ------------- | ------------ |

No row yet: add the row the script prints after the first run on the owner's Mac.
