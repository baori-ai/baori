---
name: baori-guide
description: Guides a developer using Baori inside Claude Code. Says when to start an app with baori create and when to run /baori:onboard or /baori:join instead, which local Baori MCP tool to call by its exact name, what the band line and its buttons mean, and that the assistant only proposes a release or a fix while a person signs. Use when someone starts a Baori agent app, asks whether to create, onboard or join, asks which Baori tool to call, asks to ship, roll back or fix an agent on staging, asks what the band shows, or asks the assistant to sign or release for them. Not for going live on a customer server with Egret, or for changing Baori's own source code.
---

# Baori guide

## Workflow

1. Find what the person wants: start an app, check the project, fix a failed try, ship to staging, roll back, or read the band.
2. Pick the start from the table under "Create, onboard or join". Start an app with `baori create [folder] --draft <file>`, or the MCP tool `app_create`. The app (the folder holding `baori.config.ts` and its own `.baori/`) always lands under `agents/`, even in an empty repository. `.paqad/` stays at the repository root.
3. After `baori create` or `app_create`, find which folder holds the host settings (the sandbox, the `git push` refusal). In an existing repository (git with a commit) they are in `agents/`, and create names that folder to open: stop, and ask the person to open a new session in `agents/` to work on the agent. Do not go on in this session: it has none of the protection of those settings, and the app guard of the Baori plugin refuses calls that name `agents/`. In a new project (an empty folder or a fresh `git init`) they are at the top, and the work goes on there.
4. Call the local Baori MCP tool by its exact name from the table below. Names carry no product prefix: the host shows the server name `baori`.
5. For any write (a release, a roll back, a fix), call the propose tool and hand the proposal back. A person signs it by Touch ID, a passkey or the command they type. Never sign, and never say the release is done.
6. Answer in short plain steps that name the command or tool and say who signs.

Checklist:

- [ ] create, onboard or join picked from the table
- [ ] app location given as `agents/`
- [ ] existing repository: work stopped, a new session in `agents/` asked for
- [ ] every tool named exactly as in the table
- [ ] writes only proposed, signer named as the person

## Create, onboard or join

| The repository | Run | What it does |
| -------------- | --- | ------------ |
| Has no Baori agent app yet | `baori create` | Writes the app under `agents/` and, when `.paqad/` is missing, the checks set-up with it. On an existing `.paqad/` it adds only a missing `bundle.yaml`. |
| Has code but was never set up for the checks, and you lead it | `/baori:onboard` | Sets the checks up for the whole team. Run `baori create` after it to add an agent app. |
| Was already set up by a teammate (a committed `.paqad/`) | `/baori:join` | Sets up your machine only and changes no tracked files. Never run `/baori:onboard` here. |

## The tools

| Tool | What it does |
| ---- | ------------ |
| `project_status` | Project connection and failed tries |
| `release_propose` | Propose a release to staging |
| `release_rollback_propose` | Propose going back to an earlier release |
| `fix_propose` | Propose the next fix try on staging |
| `fix_try_list` | Failed fix tries per environment |
| `run_log_list` | Server run log |
| `docs_search` | Search the Baori docs |
| `app_create` | Create the app from a draft |
| `case_save` | Save a test case |
| `step_explain` | Explain an agent's steps |
| `test_run` | Run the app's tests on fakes |
| `view_open` | Open the preview of the last session |
| `environment_list` | Environments of this project |
| `band_state_read` | What the band shows now |
| `connector_write` | Write a connector from the skeleton |
| `try_cost_estimate` | Estimate the cost of one fix try |

## Reading the band

- First line: the app name and the journey strip `discover > build > see > ship > live`, with the current chapter in brackets.
- Second line: `Waiting on you: <what>` (always shown first when set), `Working`, or `Idle`.
- Third line: `Build: <stage>, <outcome> (checks by Paqad)`, or `Paqad status not available`.
- Buttons run one tool each and none signs: Refresh (`project_status`), Ship to staging (`release_propose`), Roll back (`release_rollback_propose`), Fix it (`fix_propose`), Fix tries (`fix_try_list`), Run log (`run_log_list`).

## Gotchas

- The old names `status`, `release`, `rollback`, `fix_it`, `fix_it_tries` and `run_log` answer `tool_renamed`. Use the new name it gives.
- The fix-it loop stops after three failed tries, counted by the server. Show `fix_try_list` and ask the person what to change instead of proposing a fourth.
- When asked to sign or release for the person, say no, call the propose tool, and tell them how they sign.

## Output template

```text
1. <command or tool>: <what it does>
2. ...
Who signs: you, by <Touch ID, passkey or the command you type>.
```
