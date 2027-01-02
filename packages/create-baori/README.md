# create-baori

`npm create baori` makes a new Baori project. It runs `baori create` with the same arguments, so both give the same files. With no flag it starts from the support-triage example, in a new folder `support-triage`; `baori create` with no flag refuses instead. It needs Node 26 or later.

## Install

Nothing to install: `npm create baori` fetches it for one run.

```sh
npm create baori my-app -- --example support-triage
cd my-app/agents
npm install
npx baori dev
```

Put `--` before the flags, or npm keeps them for itself. To start from your own description:

```sh
npm create baori -- --draft draft.json
```

To keep the command on your machine instead, install it once and run `create-baori`:

```sh
npm install --global create-baori
create-baori --draft draft.json
```

`--example` copies the example into a new folder with no network call.

The draft description (`draft.json`) is the file the AI writes while you describe your agent. The command checks it, writes your app under `agents/` and prints the next step.

## Docs

See `baori create` in the [Baori docs](../baori/README.md).
