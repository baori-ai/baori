# Repository setup checklist

Settings and tooling to put in place as CI, GitHub and releases are set up. These are not code rules, so they live outside `docs/instructions/rules/`; branch, commit and PR naming are owned by Paqad's `docs/instructions/workflows/delivery-policy.yaml`. Drawn from the rules review of 3 Nov 2026 (`docs/rules-review.md`).

## Local tooling

- [x] ESLint (`typescript-eslint` strict-type-checked and stylistic-type-checked) and Prettier at the root, as `docs/instructions/rules/baori/typescript.md` describes.
- [x] `knip` and `jscpd` (threshold 0, 10 lines), run by `npm run knip` and `npm run duplicates`.
- [x] `golangci-lint` with the linters in `docs/instructions/rules/baori/go.md`, installed outside `runtime/go.mod`.
- [ ] Add lint, format, knip and duplicates to paqad's checks gate once the contract findings are fixed.
- [ ] Coverage thresholds in each package's `test` script (95% lines, branches, functions) and a Go coverage check script.
- [x] Git hooks (lefthook): Prettier and ESLint on staged TypeScript and JavaScript, `gofumpt` on staged Go, and `scripts/check-pre-push-hook.mjs` on every commit. The hooks are tracked in `.githooks`, and `npm install` points `core.hooksPath` at them.
- [ ] Add typecheck to the pre-commit hook and the unit tests to pre-push now that tech debt items 1 and 11 are fixed.
- [ ] `.nvmrc` pinned.
- [x] `engines.node` raised to `>=22.8` for the coverage flags.

## Commits and DCO

- [ ] DCO sign-off on every commit (requirements section 6). `delivery-policy.yaml` has `sign_off: false` today; set it to `true`.
- [ ] Signed commits.

## Pull requests

- [ ] At most 400 changed lines and 15 files, generated files and lockfiles excluded; larger work is split or stacked.
- [ ] PR template: What, Why, How verified, Risk and rollback.
- [ ] A changeset on every user-facing change; `minor` or `major` for a public API change, and one with every contract change.
- [ ] One code-owner approval, conversations resolved, stale approvals dismissed, the author never merges, merges through the merge queue.
- [ ] Squash merge only, with the Conventional Commit title; linear history.

## CI

- [ ] Required checks: format, lint, typecheck, unit and integration tests with coverage, build, rule scripts, knip, jscpd, gitleaks, osv-scanner, govulncheck, the milestone test once Acme Shop runs.
- [ ] The same gate as local, with the same tool versions; Linux, macOS and Windows for the SDK, Linux for the runtime.
- [ ] Every action pinned to a commit SHA, with minimal `permissions`.
- [ ] Caches keyed on the lockfile; a cache miss still passes.

## Release

- [ ] changesets drives versions; the Version Packages PR is the only commit that bumps them; `CHANGELOG.md` is generated.
- [x] npm trusted publishing (OIDC) with provenance; no long-lived npm token; publishing only from a `v<semver>` tag in CI. `.github/workflows/npm-release.yml` publishes every public package from a `v*` tag in the `npm-publish` environment, except, before launch, the held `@baori/contract`, `@baori/view` and `@baori/tokens`, which stay at `1.0.0` (see the pinnable contract technical doc).
- [ ] A person must set up, once: the `npm-publish` GitHub environment (with required reviewers), and on npmjs.com the trusted publisher for `@baori/contract` naming this repository and the `npm-release.yml` workflow. Until then the release job fails at publish.
- [x] A `contract-v<version>` tag runs `.github/workflows/contract-pack.yml`: it packs the contract tarballs and publishes them as an OCI artifact on GHCR (`packages: write`), pinned in `pins.json`.
- [ ] S6, signing with platform keys: a person signs one envelope on a Mac (Secure Enclave), a Windows PC (Windows Hello) and a Linux machine (hardware key), commits what `scripts/s6-signature.mjs assemble` writes, and runs `.github/workflows/signing-s6.yml` by hand; each signature is checked in TypeScript and Go.
- [ ] `0.x` until the first stable; the workspace packages release in lockstep.
- [ ] The runtime binary built reproducibly (`-trimpath`, `CGO_ENABLED=0`, pinned Go), signed, with a checksum and an SBOM (requirements sections 10 and 11).

## GitHub

- [ ] Rulesets on `main`: PR required, approvals, required checks, linear history, signed commits, no force push, no deletion, merge queue, a file size limit.
- [ ] `CODEOWNERS` for every path; `packages/contract` and `runtime/` owned by the maintainers.
- [ ] Issue templates (bug, feature with the sentence the API would read), the PR template, Discussions on.
- [ ] `SECURITY.md` with a private reporting address and a 72-hour acknowledgement; private vulnerability reporting on.
- [ ] `CONTRIBUTING.md`: clone, `npm install`, `npm run dev`, the gate command, DCO, changesets.
- [ ] Dependabot weekly in grouped PRs, majors on their own; secret scanning with push protection; CodeQL for TypeScript and Go.
- [ ] Labels: the commit types plus `breaking`, `good first issue`, `needs decision`, sizes. `main` is the only long-lived branch.
