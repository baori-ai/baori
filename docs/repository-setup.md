# Repository setup checklist

Settings and tooling to put in place as CI, GitHub and releases are set up. These are not code rules, so they live outside `docs/instructions/rules/`; branch, commit and PR naming are owned by Paqad's `.paqad/configs/git-workflow/` (commits in `commits.yaml`). Drawn from the rules review of 3 Nov 2026 (`docs/rules-review.md`).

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
- [x] Behind a proxy that re-signs TLS, an image build gets the proxy's CA file alone, never the folder it lies in. The scripts copy the file named in `BAORI_DOCKER_EXTRA_CA` or `--ca-file` into a folder of its own; a build you start by hand needs a folder that holds that file and nothing else. See [building behind a proxy](../CONTRIBUTING.md#building-behind-a-tls-inspecting-proxy).

## Commits and DCO

- [ ] DCO sign-off on every commit (requirements section 6). `.paqad/configs/git-workflow/commits.yaml` has `sign_off: false` today; set it to `true`. `CONTRIBUTING.md` asks for it with `git commit -s` and says that no check enforces it yet; the DCO app is [an optional owner step](#the-front-door-the-owners-steps).
- [ ] Signed commits.

## Pull requests

- [ ] At most 400 changed lines and 15 files, generated files and lockfiles excluded; larger work is split or stacked.
- [x] PR template: What, Why, How verified, Risk and rollback. `.github/pull_request_template.md`.
- [ ] Every user-facing change is described in its pull request, so the generated release notes name it; a public API change or a contract change says so in its title. `CHANGELOG.md` holds only the first releases by hand.
- [ ] One code-owner approval, conversations resolved, stale approvals dismissed, the author never merges, merges through the merge queue.
- [ ] Squash merge only, with the Conventional Commit title; linear history.

## CI

- [ ] Required checks: format, lint, typecheck, unit and integration tests with coverage, build, rule scripts, knip, jscpd, gitleaks, osv-scanner, govulncheck, the milestone test once Acme Shop runs.
- [ ] The same gate as local, with the same tool versions; Linux, macOS and Windows for the SDK, Linux for the runtime.
- [ ] Every action pinned to a commit SHA, with minimal `permissions`.
- [ ] Caches keyed on the lockfile; a cache miss still passes.

## Release

- [x] Release notes without changesets: the `v<version>` tag sets the version. `CHANGELOG.md` holds 0.1.1 and 0.2.0 by hand. After each `npm-release`, `.github/workflows/release-notes.yml` writes the GitHub release of the tag with notes generated from the merged pull requests, and leaves a release that exists as it is.
- [x] npm trusted publishing (OIDC) with provenance; no long-lived npm token; publishing only from a `v<semver>` tag in CI. `.github/workflows/npm-release.yml` publishes every public package from a `v*` tag in the `npm-publish` environment, at the version of the tag. The repository files of `@baori/contract`, `@baori/view` and `@baori/tokens` stay at `1.0.0` before launch; their npm copy carries the version of the release. Before it publishes, the workflow runs the checks of `checks.yml` on the tagged commit as parallel slices (the workspaces, the framework in four, the view, the tooling in eight and the Go runtime in two), each about ten minutes, behind one `verify` job that `publish` needs. It also needs the `pack` job, which makes the tarballs, and the clean-machine jobs, which install and walk those tarballs on Linux and macOS. After the release `after-release.yml` runs the same walk against npm.
- [x] The `npm-publish` GitHub environment, with a required reviewer.
- [ ] The seven new npm names and their trusted publishers: [the owner's steps](#the-public-install-the-owners-steps).
- [x] A `contract-v<version>` tag runs `.github/workflows/contract-pack.yml`: it packs the contract tarballs and publishes them as an OCI artifact on GHCR (`packages: write`), pinned in `pins.json`.
- [ ] S6, signing with platform keys: a person signs one envelope on a Mac (Secure Enclave), a Windows PC (Windows Hello) and a Linux machine (hardware key), commits what `scripts/s6-signature.mjs sign --helper <presence helper>` writes (on Windows, which has no helper, `assemble`), and runs `.github/workflows/signing-s6.yml` by hand; each signature is checked in TypeScript and Go.
- [ ] `0.x` until the first stable; the workspace packages release in lockstep.
- [ ] The runtime binary built reproducibly (`-trimpath`, `CGO_ENABLED=0`, pinned Go), signed, with a checksum and an SBOM (requirements sections 10 and 11).

## Presence helpers: the owner's steps

The `presence-helpers` workflow builds and tests both helpers on every change and uploads no program. To release them:

- [ ] The GitHub environment `presence-release`, with a required reviewer and `main` as its only branch.
- [ ] Test the Linux helper with a real hardware key, and the Mac helper with Touch ID and with the password of the Mac.
- [ ] On your Mac, build with `scripts/presence-helper.mjs build mac`, sign the program (`codesign --options runtime --timestamp`), pack it, sign the installer (`productsign`) with Baori's Developer ID, and have Apple notarise and staple it. The certificate stays on that Mac, never in CI.
- [ ] Name Baori's Apple Team ID in `helpers/presence/release-team`: its ten characters, as in the brackets of `Developer ID Installer: <name> (<team>)`. It is no secret. Until the file is there, no Mac installer passes the check, whoever signed it.
- [ ] Name the public SSH key that signs the Linux programs in `helpers/presence/release-signers`, as `release@baori <public key>`. Use a key on a hardware key.
- [ ] Build the Linux helper on x64 and on arm64 as `baori-presence-helper-linux-<processor>`, write its list with `scripts/presence-helper.mjs sbom <file> > <file>.cdx.json`, and sign it with `ssh-keygen -Y sign -n baori-presence-helper -f <key> <file>`.
- [ ] Make a draft release `presence-v<version>` with `baori-presence-helper-<version>.pkg`, the two Linux programs and their `.sig` and `.cdx.json` files, then run the workflow by hand on `main` with that tag. It checks every signature and every list, and publishes the release only when all are right and no file changed meanwhile. A run that stopped half way can be run again.
- [ ] Copy the last block of the run's summary into `packages/baori/presence-helpers.json`, so `baori doctor` knows the released helpers. It holds the sha256 of the program each system has once it is installed (`darwin-arm64`, `darwin-x64`, `linux-x64`, `linux-arm64`), which on a Mac is not that of the installer. `scripts/presence-helper.mjs record <file>...` prints the same.

## Plugins, Homebrew and the marketplace: the owner's steps

After each finished npm release `plugin-after-release` starts `plugin-publish` on the tag of that release. It follows only a push to this repository, so no pull request can start it; `after-release` and `release-notes` follow the same rule. Each of its three writing jobs is off, and green, until its repository variable is exactly `on`. A job that is on without its token is red and names the secret.

| Job           | Variable                    | Environment and secret                           | The token may write to                                            |
| ------------- | --------------------------- | ------------------------------------------------ | ----------------------------------------------------------------- |
| `push`        | `BAORI_PLUGIN_PUBLISH`      | `plugin-release`, `BAORI_PLUGIN_TOKEN`           | `baori-ai/baori-claude-plugin` and `baori-ai/baori-openai-plugin` |
| `homebrew`    | `BAORI_HOMEBREW_PUBLISH`    | `homebrew-release`, `BAORI_HOMEBREW_TOKEN`       | `Eliyce/homebrew-tap`                                             |
| `marketplace` | `BAORI_MARKETPLACE_PUBLISH` | `marketplace-release`, `BAORI_MARKETPLACE_TOKEN` | `Eliyce/plugins`                                                  |

- [ ] The three environments, each with a required reviewer and, under "Deployment branches and tags", one rule and no other: the tag `v*`. The workflow runs on the release tag, so a rule for `main` would hold every job back. Do [step 4 of the public install](#the-public-install-the-owners-steps) first: it lets only you make such a tag. Each secret is a fine-grained token with contents write on the repositories of its row and nothing else.
- [ ] Add Baori's entry once, by hand, to `.claude-plugin/marketplace.json` and `.agents/plugins/marketplace.json` in `Eliyce/plugins`. A release only moves that entry and touches no other.
- [ ] Run it by hand on the tag of a release: `gh workflow run plugin-publish.yml --repo baori-ai/baori --ref v0.2.0`. It runs dry, needs no secret and says what each job would change. A run on a branch is refused.
- [ ] To push a release again after a red job, or one that went out before its variable was `on`: `gh workflow run plugin-publish.yml --repo baori-ai/baori --ref v0.2.0 -f dry_run=false`.
- [ ] Set the variables: the plugins and the formula once a release installs from npm, the marketplace on launch day.
- [ ] Install the Codex plugin once in Codex itself. Its files follow the shape of Paqad's published plugin; no Codex has loaded Baori's yet.

## GitHub

- [ ] Rulesets on `main`: PR required, approvals, required checks, linear history, signed commits, no force push, no deletion, merge queue, a file size limit.
- [x] `CODEOWNERS` for every path; `packages/contract` and `runtime/` owned by the maintainers. `.github/CODEOWNERS` also gives `.github/` and `SECURITY.md` to them. Requiring their review on `main` is [an owner step](#the-front-door-the-owners-steps).
- [x] Issue templates (bug, feature with the sentence the API would read), the PR template, Discussions on. The forms and their `config.yml` are under `.github/ISSUE_TEMPLATE/`; the categories and a welcome post are [an owner step](#the-front-door-the-owners-steps).
- [ ] `SECURITY.md` with a private reporting route and a 72-hour acknowledgement; private vulnerability reporting on. Written; the owner switches reporting on, [step 1](#the-front-door-the-owners-steps).
- [x] `CONTRIBUTING.md`: clone, `npm install`, `npm run dev`, the gate command, DCO, and how releases and their notes are made. No changesets: the repository has none.
- [ ] Dependabot weekly in grouped PRs, majors on their own; secret scanning with push protection; CodeQL for TypeScript and Go.
- [ ] Labels: the commit types plus `breaking`, `good first issue`, `needs decision`, sizes. `main` is the only long-lived branch.

## The public install: the owner's steps

Do these in this order. None asks you to edit, build or commit anything. Do steps 3 to 6 on one day: from step 3 until the release in step 6, `npm install baori@0.1.1` no longer ends in a 404, but it installs an empty contract, view and tokens, so that `baori` does not work.

1. **Check the npm account, once.** This does not hold up the other steps.
   - Do: open `https://www.npmjs.com/settings/~/profile` and `https://www.npmjs.com/settings/~/tokens`.
   - Expect: two-factor sign-in is on, and there are no old tokens.
   - If not: switch two-factor sign-in on, and delete every token.
2. **Approve and merge the pull request of the public install (branch `feature/155-public-install-part-a`).**
   - Do: open the pull request. If it shows "Approve and run workflows", choose it: GitHub holds the checks of a first-time contributor until a maintainer agrees. Wait until the check `gate` is green, then run `gh pr review <number> --repo baori-ai/baori --approve`, then `gh pr merge <number> --repo baori-ai/baori --merge`.
   - Expect: `gh pr view <number> --repo baori-ai/baori --json state` says `MERGED`.
   - If not:
     - `gate` is red: do not merge. Send the pull request to the developer and stop here.
     - `gate` is missing: the checks still run, or still wait for "Approve and run workflows".
     - The branch is behind `main`: ask the developer to update it. An update removes your approval, so wait for `gate` and approve again.
     - It still says "the base branch policy prohibits the merge" after your approval, with `gate` green and the branch up to date: only then use `--admin`, in this order. A commit pushed after your approval gives the same message; if there is one, wait for `gate` and approve again first.
       1. Read the commit: `gh pr view <number> --repo baori-ai/baori --json headRefOid --jq .headRefOid`.
       2. Then look at the checks: `gh pr checks <number> --repo baori-ai/baori --required`. Go on only if `gate` passes now.
       3. Merge that very commit: `gh pr merge <number> --repo baori-ai/baori --merge --admin --match-head-commit <sha>`. If it refuses because the commit changed, start this step again.

       Never use `--admin` to get past a red or missing `gate`.
3. **Set up the seven new npm names, once.** On your Mac, in your copy of the repository, on `main`:
   - Do: `git switch main && git pull && npm login`, then look first with `node scripts/npm-release/set-up-names.mjs`, then do it with `node scripts/npm-release/set-up-names.mjs --publish`. npm asks for its own two-factor confirmation, perhaps more than once; choose its five-minute skip when it offers one.
   - Expect: one line for each of the seven names, each ending in "trusted publisher set" or "trusted publisher is right already".
   - If not: run the same command again; it goes on where it stopped and never publishes to a name that exists. For "HAS A DIFFERENT TRUSTED PUBLISHER", or if npm refuses again, open the address in the line and set it by hand: GitHub Actions, `baori-ai/baori`, workflow `npm-release.yml`, environment `npm-publish`, publish allowed.
4. **Let only the owner make, move or delete release tags, once.**
   - Do:

     ```sh
     gh api --method POST repos/baori-ai/baori/rulesets --input - <<'JSON'
     {
       "name": "Only the owner makes release tags",
       "target": "tag",
       "enforcement": "active",
       "conditions": { "ref_name": { "include": ["refs/tags/v*", "refs/tags/contract-v*"], "exclude": [] } },
       "rules": [{ "type": "creation" }, { "type": "update" }, { "type": "deletion" }],
       "bypass_actors": [{ "actor_id": 66885940, "actor_type": "User", "bypass_mode": "always" }]
     }
     JSON
     ```

   - Expect: `gh api repos/baori-ai/baori/rulesets --jq '.[] | [.name, .target, .enforcement] | @tsv'` shows `Only the owner makes release tags`, `tag`, `active`. The number 66885940 is the GitHub user `HLasani`, the only one who may then make these tags. An administrator of the repository can still edit or remove the ruleset, so keep that list short.
   - If the owner changes: open the ruleset under Settings, Rules, Rulesets, and put the new owner in its bypass list in place of `HLasani`.
   - If not: an answer 403 or 404 means that `gh` is signed in as somebody else: run `gh auth login` as the owner. An answer 422 names the field it refuses; send it to the developer and go on with step 5.
5. **Tag the release, straight after step 3.** The tag is the version in `packages/baori/package.json` on `main`, which is 0.2.0 now; a tag of another version is refused. Tag after the pull request of the development items is merged, or 0.2.0 goes out without them.
   - Do: `git switch main && git pull && git tag v0.2.0 && git push origin v0.2.0`.
   - Expect: `gh run list --repo baori-ai/baori --workflow npm-release.yml --limit 1` shows a run for `v0.2.0`.
   - If not: "the tag already exists" means it was pushed before; look at its run.
6. **Approve the publish.** Wait until `verify`, `pack`, `clean-machine` and `clean-machine-macos` are green in that run.
   - If one of these four is red or was skipped: do not approve. This run has published nothing; npm holds only the seven placeholders of step 3. Run `gh run rerun <run id> --failed --repo baori-ai/baori` once. If a job is red again, send its name and the run to the developer and stop here. Until a release is out, `npm install baori@0.1.1` ends without an error, but `baori` does not work.
   - Do: open the run with `gh run view --repo baori-ai/baori --web <run id>`, choose Review deployments, `npm-publish`, Approve.
   - Expect: `publish` ends green, and `npm view baori version` and `npm view create-baori version` both say `0.2.0`. The `after-release` workflow then starts by itself and ends green on Linux and macOS.
   - If not: a red `publish` names what it refused and has published nothing that is wrong. Choose "Re-run failed jobs"; it skips what npm already holds with the same content. When `after-release` says "not on npm yet", run it again later with `gh workflow run after-release.yml --repo baori-ai/baori -f version=0.2.0`. When it says "broken", send its last line to the developer.

**When a release turns out bad.** Publish a new version. Until it is there, move `latest` back by hand on your own machine, for `baori` and for `create-baori`: `npm dist-tag add baori@<the good version> latest`. No workflow or script moves a tag.

Deprecating the seven placeholders afterwards is optional: `npm deprecate @baori/contract@0.0.1 "an empty placeholder"`, and the same for the other six.

## The front door: the owner's steps

None asks you to edit, build or commit anything. Steps 1 to 4 can be done at any time; step 5 waits until the front door is on `main`.

1. **Switch on private vulnerability reporting.**
   - Do: Settings, Code security, Private vulnerability reporting, Enable. Or run `gh api --method PUT repos/baori-ai/baori/private-vulnerability-reporting`.
   - Expect: `gh api repos/baori-ai/baori/private-vulnerability-reporting --jq .enabled` prints `true`, and the Security tab shows "Report a vulnerability".
   - If not: a 403 or 404 means that `gh` is signed in as somebody else: run `gh auth login` as the owner.
2. **Require review from code owners on `main`, and check the code owners file.**
   - Do: in the branch rule or ruleset of `main` (Settings, Rules), switch on "Require review from Code Owners".
   - Expect: `gh api repos/baori-ai/baori/codeowners/errors --jq '.errors | length'` prints `0`, and `.github/CODEOWNERS` on GitHub shows no warning.
   - If not: an error names the line. `@HLasani` needs write access to the repository; give it, or send the error to the developer.
3. **Set the repository's description, website link and topics.**
   - Do: `gh repo edit baori-ai/baori --description "<one sentence>" --homepage "<the website>" --add-topic ai-agents,typescript,go`, with your own words and topics.
   - Expect: the About box on the repository's front page shows them.
   - If not: run `gh auth login` as the owner and run it again.
4. **Set up the Discussions categories and post a welcome.**
   - Do: in the Discussions tab, edit the categories (for example Q&A, Ideas, Show and tell, Announcements), then post a short welcome and pin it.
   - Expect: "Ask a question" on the new issue page opens the Discussions with your categories.
   - If not: Settings, General, Features: tick Discussions.
5. **Once, after the front door is on `main`: the notes of v0.1.1.**
   - Do: `gh workflow run release-notes.yml --repo baori-ai/baori -f tag=v0.1.1`.
   - Expect: `gh release view v0.1.1 --repo baori-ai/baori` shows the release with its notes. Later releases get theirs by themselves after `npm-release`.
   - If not: "exists already" means the release is there; edit its notes on GitHub if you wish. Any other red run: send its last lines to the developer.
6. **Optional: enforce the DCO sign-off.**
   - Do: install the free [DCO app](https://github.com/apps/dco) on `baori-ai/baori`, then add its `DCO` check to the required checks of `main`.
   - Expect: each pull request shows a `DCO` check.
   - Then: tell the developer, so `CONTRIBUTING.md` stops saying that no check enforces it.
