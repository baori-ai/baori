# Baori

Build agents your team can understand and control.

Baori is a framework for production AI agents. You write steps and a flow in TypeScript, declare what the agent may do in `agent.yaml`, and a Go runtime (the guard) runs it: keys held, calls fenced, risky actions approved by a person, every step visible on a living view, and the evidence kept.

A baori is a stepwell: steps that lead people down to something powerful and essential. Baori gives developers understandable steps to reach the power of AI.

## Status

Baori 0.1.1 is on npm. It was the first release, and its public install does not work. Baori 0.1.2, the next release, is the first with a public install that works. `npm view baori version` prints the version npm has now. The contract's release tag stays `contract-v1.0.0-rc.4` until it is frozen, and its npm package, `@baori/contract`, carries the version of each Baori release. [The changelog](CHANGELOG.md) says what each release holds.

## Install

You need Node 25 or later on macOS or Linux, and nothing else. This works from Baori 0.1.2 on; `npm view baori version` prints the version npm has now. With an earlier one, [try it from a clone](#try-it-from-a-clone).

```bash
npm create baori my-app -- --example support-triage
cd my-app/agents
npm install
npx baori build
npx baori dev
```

`npm create baori` with no flag makes the same example in the folder `support-triage`. Always put `--` before the flags, or npm keeps them for itself. Upgrade all Baori packages together: they are released as one tested set, at one version.

### Try it from a clone

```bash
npm install
npm run build
cd examples/acme-shop/agents
npm run dev
```

In a clone dev builds the guard, so this needs Go, and no key. It prints a command that starts a refund on fakes, which pauses for an approval, and a command that answers it. See [the CLI](docs/modules/framework/features/cli/business.md). It runs on Mac and Linux only, and `kill -9` on it leaves its guard running. See [its limits](docs/modules/framework/features/cli/business.md#limits).

## The examples

Five examples ship with Baori. Each plays on fakes, with no key and no account.

- [Acme Shop](examples/acme-shop/README.md): a refund desk for a made-up webshop, with an approval over 100 EUR. `npm create baori my-app -- --example acme-shop`
- [Ask the Handbook](examples/ask-the-handbook/README.md): answers a staff question from the team's own documents, and names the document. `npm create baori my-app -- --example ask-the-handbook`
- [Lead follow-up](examples/lead-follow-up/README.md): answers each new HubSpot lead the same day, after a person approves. `npm create baori my-app -- --example lead-follow-up`
- [Meeting follow-up](examples/meeting-follow-up/README.md): drafts the email after a meeting and proposes the next one, approved in Teams. `npm create baori my-app -- --example meeting-follow-up`
- [Support triage](examples/support-triage/README.md): answers every Zendesk ticket from what the shop wrote down. `npm create baori my-app -- --example support-triage`

## Traces in five minutes

[Traces in Langfuse or Grafana](docs/instructions/telemetry/README.md) takes a running agent to its traces in five minutes. The guard exports one OpenTelemetry trace per run.

## Where to go next

- [`CONTRIBUTING.md`](CONTRIBUTING.md): how to build, test and change Baori, and how releases are made.
- [`SECURITY.md`](SECURITY.md): how to report a vulnerability privately.
- [`CHANGELOG.md`](CHANGELOG.md) and [the releases](https://github.com/baori-ai/baori/releases): what each version holds.
- [`docs/requirements.md`](docs/requirements.md): the full requirements, the one document to read first.
- [`docs/launch-scope.md`](docs/launch-scope.md): the ten items that ship before the public launch, with what exists today.
- [`packages/contract`](packages/contract): the contract everything meets at: JSON Schemas for the plan, `agent.yaml` and the event stream, with the refund agent as the hand-written example and tests that validate it.

## Licence

MIT.
