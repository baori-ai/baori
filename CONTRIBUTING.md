# Contributing to Baori

Thank you for helping. This page takes you from a clone to a merged pull request, and says how releases are made.

Ask a question in [the Discussions](https://github.com/baori-ai/baori/discussions) or, until they are set up, in an issue. Report a vulnerability privately, as [`SECURITY.md`](SECURITY.md) says, never in an issue.

## What you need

- Node 25 or later, on macOS or Linux.
- Go as `runtime/go.mod` names it, for the guard. Go 1.27 or later today.
- For Go changes, `gofumpt` and `golangci-lint`.

## From a clone to a pull request

1. Clone the repository and go into it:

   ```bash
   git clone https://github.com/baori-ai/baori.git
   cd baori
   ```

2. Run `npm install`. It also points git's `core.hooksPath` at `.githooks`, so lefthook's hooks run on every commit and push.
3. Run `npm run build`. It builds the packages the examples use.
4. Run `npm run dev`. It runs the Acme Shop demo on fakes, with no key.
5. Make your change on a branch, with its tests. The rules a change follows are under [`docs/instructions/rules/`](docs/instructions/rules/).
6. Run the gate: `node scripts/checks.mjs`. If it is red, fix what it names and run it again.
7. Push your branch. The pre-push hook runs the gate again. If it is red, the push stops: fix it and push again.
8. Open a pull request. Its template asks for What, Why, How verified, and Risk and rollback. A code owner reviews it.

## The gate

The gate is `node scripts/checks.mjs`. The same command runs on your laptop, in the pre-push hook, in paqad's checks stage and in CI. The `checks` job of lefthook's pre-push runs it through `.githooks/pre-push`.

It checks only the areas your change touches, compared with `origin/main`. A change to a shared file, such as `package.json` or anything under `.github/`, runs every area.

- `node scripts/checks.mjs --all` runs every check.
- `node scripts/checks.mjs --stage <name>` runs one stage.
- `node scripts/checks.mjs --plan` prints what would run, and runs nothing.

## The hooks

- Pre-commit runs `pre-push-hook-intact`, `prettier`, `eslint`, `typecheck` and `gofumpt` on the files you stage.
- Pre-push runs paqad's push check and the gate.

## Commits

Write each commit message as `<issue>: <plain summary>`, such as `155: Give a private way to report a vulnerability`. Write the summary for a person who does not read code.

Sign off every commit with the [Developer Certificate of Origin](https://developercertificate.org/). Your sign-off says that you wrote the change, or have the right to send it, under the repository's licence. Commit with `git commit -s`, which adds a `Signed-off-by` line with your name and email.

Forgot the sign-off? Run `git commit --amend -s` for the last commit, or `git rebase --signoff main` for every commit on your branch, then push again.

No check enforces the sign-off yet. Please add it anyway.

## Releases

Contributors never publish. All packages move at one version.

1. The owner pushes a `v<version>` tag, such as `v0.2.0`, on a commit of `main`.
2. `.github/workflows/npm-release.yml` checks that commit, packs the tarballs, and walks them on clean Linux and macOS machines. It then publishes from the `npm-publish` environment with npm trusted publishing: OIDC, with no token.
3. `.github/workflows/after-release.yml` then installs the release from npm and checks its provenance.
4. `.github/workflows/release-notes.yml` writes the GitHub release notes from the pull requests merged since the previous `v<version>` tag, so `contract-v*` releases never set the range.

[`CHANGELOG.md`](CHANGELOG.md) holds the first releases by hand. Later versions are on [the releases page](https://github.com/baori-ai/baori/releases).

A `contract-v<version>` tag runs `.github/workflows/contract-pack.yml` instead. It makes its own GitHub release of the contract, with fixed notes.

## Building behind a TLS-inspecting proxy

A proxy that re-signs TLS breaks `dnf install` in the runtime image's amazonlinux stage and Go module downloads in its
golang stage, since neither trusts the proxy's CA. The Dockerfiles in `docker/runtime` take that CA in their build stages
only, never in the image that ships. For the Docker proofs, name the PEM file by its absolute path:

```bash
BAORI_DOCKER_EXTRA_CA=$HOME/proxy-ca/proxy-ca.pem npm run test:dockerproofs
```

The scripts copy that one file into a folder of its own first, because a build gets every file of the folder it is given.
When you call `docker buildx build` yourself, give a folder that holds the PEM file and nothing else, never one with a key
in it:

```bash
docker buildx build --build-context extra-ca=$HOME/proxy-ca --build-arg EXTRA_CA_FILE=proxy-ca.pem -f docker/runtime/Dockerfile .
```

The same variable gives the file to the container of the clean-machine check, mounted read-only, so npm can fetch the
public packages: `BAORI_DOCKER_EXTRA_CA=$HOME/proxy-ca/proxy-ca.pem node scripts/checks.mjs --only clean-machine`.

For `go` on the host, point it at the CA with `SSL_CERT_FILE=$HOME/proxy-ca/proxy-ca.pem`, or set `GOPROXY` to a module
proxy the network allows. Never commit the corporate CA or a Dockerfile that names it.
