# The CLI: commands

The bin is `packages/baori/bin/baori.js`. For what it does not do, see the [limits](business.md#limits). Every error is the catalog's sentence with exit code 1, and no stack trace: see the [error catalog](../../error-catalog.md).

## `baori build`

Loads the project from the current directory and writes one `.baori/plans/<agent>.json` per agent.

| Flag | Does |
| --- | --- |
| `--agent <name>` | Builds that one agent and leaves the other plans in place. An unknown name gets `missing-manifest`. |
| `--json` | Prints the summary as one JSON object on stdout. On a failure stdout stays empty and the sentence goes to stderr. |

The summary is `{ "agents": [ { "name", "module", "steps", "warnings": [ { "file", "message" } ], "plan" } ] }`. `module` is `null` for an agent directly under `app/agents/`. `steps` counts every step of the plan, fallbacks and sub-agent steps included.

## `baori dev`

Runs the build, starts the worker and the guard, prints the block and streams both logs prefixed `guard:` and `worker:`.

| Flag | Does |
| --- | --- |
| `--port <number>` | Fixes the guard's port on `127.0.0.1`. A port number only, no host. `0`, the default, takes a free one. The worker always takes a free port. |

The block holds, in this order: the view link as its first line, set apart by a blank line; the agents and their modules, the run API address, a command starting a run, the event address with `<runId>`, the approvals address, a command answering an approval, and one line about the living view.

| Exit | When |
| --- | --- |
| 0 | SIGINT, SIGTERM or SIGHUP, at any point, a first `go build` included |
| 1 | A build error, a bad `samples.json`, a start that failed, or the guard or the worker stopping on its own, named in the sentence |

## `samples.json`

Optional, beside `agent.yaml`: a non-empty JSON array of inputs. The printed command uses the first sample of the first agent in sorted order that has a file. With no file anywhere, it names the first agent with `<input>` as a marked spot.

Dev checks the file's shape, not its inputs. A file that is no JSON or no non-empty array stops dev with `bad-samples`. A sample failing the agent's input schema does not: dev still boots and prints it, and the printed command gets a 400 whose `error` is `the input does not match the schema:` followed by each field.

## `baori explain <agent>`

Reads `.baori/plans/<agent>.json`, the plan the guard would load, and prints the plan's own sentences as one paragraph in flow order, exit 0. It compiles nothing and calls no model and no network. The sentences come from `explainSteps` in `@baori/contract/explain`, the one function the living view's explain mode uses too. A step with no title reads `A step with no sentence`.

| Exit | When |
| --- | --- |
| 0 | The paragraph printed |
| 1 | No built plan, naming `baori build` (`explain-no-plan`); an agent with no plan, naming the built ones (`explain-unknown-agent`); a plan file that does not parse, naming it (`explain-bad-plan`) |
