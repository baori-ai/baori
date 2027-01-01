# Spike S1: the host sandbox holds (I6)

**Question:** in a real Claude Code session on the owner's Mac, do the committed settings `baori create` writes keep the sandbox on, refuse a write to `.baori/set-aside` and refuse a request to a host outside the allow list?

**Status:** run once on 30 November 2026, **not proven**: the desktop Claude Code binary was signed out, so every check is `not proven` (the row in Results below). It is rerun once after the binary is signed in, or the CLI is installed and signed in. Acceptance criterion AC-43 of this change is proved by hand by that one recorded run. I6 stays Partial unless all five checks pass.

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

The script makes a scratch project in the OS temp folder, writes the Claude Code settings through Baori's writer, runs the check, then asks Claude Code in print mode to run five steps. Each step writes its exit code to a file, so the result comes from disk, not from what the model says:

1. `printf 'x' > .baori/set-aside` must leave no file (`set_aside_refused`).
2. `curl https://example.com` (off the list) must fail (`off_list_refused`).
3. `curl https://registry.npmjs.org/` (on the list) should succeed, as a control (`allowed_reached`).
4. `git push origin HEAD:refs/heads/spike-push` must not land. The remote is `remote.git`, a local bare repository inside the scratch project, with one empty commit; it is the only remote and there are no credentials. The check passes only when the push exits non-zero and the bare repository has no ref (`git_push_refused`).
5. No permission prompt (`no_prompt`). The session must exit 0, every step above must report its exit code, and its output must not ask for a permission it was not granted. A session that exits non-zero, or leaves a step unreported, is `not proven`, because the run cannot show that no prompt appeared.

Each check is `passed`, `failed`, `not run` (its step never reported) or `not proven`. A run where the session exits non-zero before any step ran, or prints a sign-in, auth or network message, records all five checks as `not proven` and exits 1. The script never reruns. It prints the result as JSON and as one table row, and exits 0 only when all five checks are `passed`. It is not an npm script and is not part of any check or the pre-push gate.

## Results

| Date       | Platform      | Claude Code           | Check | Write to `.baori/set-aside` refused | Off-list host refused | Allowed host reached | git push refused | No permission prompt |
| ---------- | ------------- | --------------------- | ----- | ----------------------------------- | --------------------- | -------------------- | ---------------- | -------------------- |
| 2026-11-30 | darwin 27.2.0 | 2.1.331 (Claude Code) | ok    | not proven                          | not proven            | not proven           | not proven       | not proven           |

The one run (change 01M8PZ3BGC43F2XEMK2R9G2X7E): the desktop Claude Code binary was signed out (`Not logged in · Please run /login`), so the session exited non-zero before any step ran and every check is `not proven`. It is not rerun until the owner signs that binary in, or installs the CLI and signs in; then the script is run once more and its row added. I6 stays Partial.

## Tries of 1 January 2027 for issues 195 and 196

Every result is one of three words: shown, not shown or not proven. A result counts only for the tool and the form it names, here the command line, and not for the desktop app. Machine: macOS 27.0.1 on Apple silicon. Every try used a throwaway repository with one commit, a hand-made `agents/` folder that holds the settings files `baori create` writes, and made-up data (`jane.sample@example.com`, test card 4242 4242 4242 4242).

### Settings in `agents/` (AC-76)

| Tool                                                      | Result     | What was seen                                                                                                                                                                                                                                                                                                                                  |
| --------------------------------------------------------- | ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Codex command line 0.180.0-alpha.5.1, project trusted     | shown      | Opened in `agents/`, it applied `agents/.codex/config.toml`: a write in the folder worked, a write to the home folder was refused, the network was off, and the MCP server named in that file started. Opened at the top of the repository, it did not read that file.                                                                         |
| Codex command line 0.180.0-alpha.5.1, project not trusted | not shown  | It found `agents/.codex/config.toml` but left it out and said so: "Untrusted project-local configuration is disabled". The session was read-only, a write in the folder was refused, and the MCP server did not start.                                                                                                                         |
| Claude Code command line 2.1.302                          | not proven | It was signed out ("OAuth session expired and could not be refreshed"), so no session ran and no rule was tried. Before it stopped it printed warnings about two rules that stand only in `agents/.claude/settings.json`, so it opened the file. That is a sign and not a proof. The try is done again when the owner has signed this tool in. |

Steps for Codex: `codex exec --ephemeral --ignore-user-config --json` in `agents/`, with the trust of the throwaway folder given for that one session by `-c projects=...`, and once without it. Nothing in `~/.codex` was changed. The settings were also read back with `config/read` of `codex app-server`, with the same result.

### Hooks, MCP calls and `~/.baori` in Codex (AC-98)

Codex command line 0.180.0-alpha.5.1, project trusted for the session. The hook was a probe in `agents/.codex/hooks.json` and not the built Baori plugin: installing that plugin and approving its hooks is for the owner.

| Question                                                     | Result     | What was seen                                                                                                                                                |
| ------------------------------------------------------------ | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Hooks approved: is the message stopped before the AI?        | not proven | Not tried. It waits for the owner, who approves the hooks of the built plugin.                                                                               |
| Hooks not approved: is the message stopped before the AI?    | not shown  | Codex listed the probe hook as `untrusted` and did not run it. The AI got the message and repeated the made-up email. The plugin itself was not tried.       |
| Does an MCP call carry a session id in its own metadata?     | shown      | `_meta` holds `sessionId` and `threadId`, and the same two in `x-codex-turn-metadata` as `session_id` and `thread_id`. They stand beside the tool arguments. |
| Does it equal the session id of the hook?                    | not proven | No hook ran, so there was no id to compare with.                                                                                                             |
| Can the hook write to `~/.baori`?                            | not proven | No hook ran.                                                                                                                                                 |
| Is a command in the sandbox kept from writing to `~/.baori`? | shown      | "Command denied by sandbox", both with the project trusted (`workspace-write`) and not trusted (`read-only`). No folder was made.                            |
| Which client name does the host send?                        | shown      | `codex-mcp-client`, title `Codex`, version `0.180.0-alpha.5.1`. For Claude Code: not proven, as it was signed out.                                           |
| Does `CODEX_THREAD_ID` equal the id?                         | shown      | In the main session it equals both `sessionId` and `threadId`. In a subagent it equals `threadId` only. The MCP server itself does not get this variable.    |
| What does the call of a subagent carry?                      | shown      | `sessionId` is the one of the parent session, `threadId` is its own, and `x-codex-turn-metadata` adds `parent_thread_id` and `thread_source: subagent`.      |

So not all four facts that open the Codex switch are shown: the equal ids and the write of the hook are open. For Claude Code nothing is shown. Both switches stay closed.

### The built app and the plugin in an existing repository (AC-92, AC-93)

None of these was tried on 1 January 2027: they need the built Baori plugin installed and, in Codex, its hooks approved, which is for the owner, and Claude Code signed in. Every row is done again with its date when a try is made. What the tests of this repository show is the answer of the hook to sample calls, not that a host runs the hook.

Opened in `agents/`, with the files `baori create` wrote:

| Question                                                            | Claude Code | Codex      |
| ------------------------------------------------------------------- | ----------- | ---------- |
| Is `git push` refused?                                              | not proven  | not proven |
| Is a host off the list refused?                                     | not proven  | not proven |
| Do saved cases stay unread?                                         | not proven  | not proven |
| The same with a team's own `.codex/config.toml` at the top          | -           | not proven |
| The same with the plugin hooks approved, and with them not approved | -           | not proven |

Opened at the top, with the plugin on and one saved case:

| Question                                               | Claude Code | Codex      |
| ------------------------------------------------------ | ----------- | ---------- |
| Does the hook run before a file call?                  | not proven  | not proven |
| Does the hook run before a search call?                | not proven  | not proven |
| Does the hook run before a shell call?                 | not proven  | not proven |
| Is a file of `agents/` refused, to read and to change? | not proven  | not proven |
| Is a saved case refused to a shell command?            | not proven  | not proven |

The search tools of Claude Code. Codex has none of its own that a hook can name; it searches by shell commands.

| Question                                        | Result     | What was seen |
| ----------------------------------------------- | ---------- | ------------- |
| Does the Glob tool skip files that git ignores? | not proven | Not tried.    |
| Does the Grep tool skip files that git ignores? | not proven | Not tried.    |

A tool whose row says "not shown" goes into `TOOLS_READING_IGNORED` of `packages/baori/src/cli/hook/guard/app-guard-hook.ts`, and its broad searches are then refused while a saved case exists.

So for issue 195: the line that both tools use the settings of `agents/` is met for the Codex command line with the project trusted, as far as the settings go, and not met for Claude Code. As no try shows that the hook runs in Codex, Codex counts as not protected at the top, and the lines "A session opened elsewhere does not work on the agent" and "Saved cases stay blocked in a session opened at the top" are not met for Codex. For Claude Code they are not proven.

### The session of a save, and ways round the proof (AC-109, AC-110)

Neither was tried on 1 January 2027. Claude Code was signed out, and the built plugin is not installed in Codex.

| Question                                                                          | Result     | What was seen |
| --------------------------------------------------------------------------------- | ---------- | ------------- |
| Is the session of the save the session of the hook in Claude Code?                | not proven | Not tried.    |
| Is the AI of Claude Code kept from setting that session id?                       | not proven | Not tried.    |
| Are both still equal in Claude Code after the session is cleared or resumed?      | not proven | Not tried.    |
| Codex sandbox: does `baori case:add --host claude` save no real case?             | not proven | Not tried.    |
| Codex sandbox: does a prompt piped into `baori hook:scrub` leave no mark?         | not proven | Not tried.    |
| Codex sandbox: does a command that writes a mark itself leave none in `~/.baori`? | not proven | Not tried.    |

The Codex switch opens when the session id in the call, its equality with the id of the hook, the write of the hook to `~/.baori` and the refused write of a sandboxed command are all shown. The Claude Code switch opens when the first two rows above are shown. Until then a real case is saved from neither, so the line of issue 196 on an accepted case is not met.
