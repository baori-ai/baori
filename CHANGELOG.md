# Changelog

What each Baori release holds, newest first. Every Baori package is released at one version. This file holds the first releases by hand. From 0.1.2 on, each release also has notes on [the releases page](https://github.com/baori-ai/baori/releases), written from its merged pull requests, and later versions are listed there.

## 0.1.2, the next release

The first release with a public install that works.

- `@baori/contract`, `@baori/view` and `@baori/tokens` are on npm, in the 0.x line, at the version of the release.
- The guard and the deploy program ship as ready programs, one npm package for each platform, for macOS and Linux on arm64 and x64. No Go is needed.
- Before each start, `baori` checks the program's sha256 and version, and refuses a program built for another processor.
- `baori release --location <name>` sends a release to a location gate with the signed image `baori deploy` recorded. The location is inside the signed upload, so it works at that location only. A gate now refuses an upload that names no location.
- A location gate takes signed operations at one route: sleep, wake and the emergency stop. Egret asks with a gate key you pin in `BAORI_EGRET_GATE_KEYS`; with none set it may ask nothing. That key works at no other route.
- An emergency stop on AWS keeps the console reachable. It raises the flag first, so new runs are refused at once, then lowers the function to 10 copies plus 8 for each run still running. The answer and the Controls page name a half that failed, and releasing puts your earlier cap back first. Existing installs must grant the function's role two more rights: see [docs/drivers/aws.md](docs/drivers/aws.md#emergency-stop).
- On AWS a location gate sets whether the run database pauses when idle or stays awake, and wakes it with an answer within 5 seconds. Setting it needs one more right, `rds:ModifyDBCluster` on Baori's own clusters: replace the granted policy as `docs/drivers/aws.md` says.
- Each run on AWS records the release, the function version and the store schema it started on. `guard pins`, and the gate operation `pinned_runs.read`, say per release how many runs are not finished and since when, and never name a run. A rollback on AWS goes only to a release you name.
- `baori deploy --remove` takes an environment away on AWS and on a server, keeps its data and lists it. A location gate does the same on AWS with `running.remove`: Egret may remove staging, and only a present person production. A test environment an older gate attached counts as production until a present person attaches it once more. Both are refused while a run is not finished, with how many and since when.
- A location gate on AWS sets how long run folders are kept after their run is resolved, 14 to 30 days, with `lifecycle.set`. A signed plan that keeps them longer still counts. Egret may lengthen it and never shorten it.
- On AWS at most 5 older releases may have runs that are not finished. The deploy that would make a sixth is refused with `gate-pin-limit` and its counts, before it pushes an image or attaches anything, until runs finish or a person signs at the gate to keep or cancel them, up to 10. A rollback and an emergency stop are never held back.
- When the store cannot say for a moment whether a parallel branch has ended, the branches start nothing more and the run goes on by itself later. A step never runs twice because of it.
- `baori deploy --estimate` says for AWS, Azure and Google Cloud that lanes add no cost: they only cap how much runs at once.
- On AWS a waiting run goes on with the function version it started on, also after a deploy or a rollback. When that version is gone, its release was pulled or the store schema changed, the run stays parked, says why and is listed under Needs you. On a server, Azure, Google Cloud and DigitalOcean only the plan is pinned.
- `baori deploy --target aws --images` says which agent images are still needed, by the live version, a run that is not finished or a rollback, and which are safe to delete. It only reads: Baori deletes no image.
- `egret_access.end` ends Egret's access to a location gate: it wakes each run database once, leaves it as a person chose or pausing when idle, and then refuses every operation of Egret's key. Only a present person gives it back, with `egret_access.restore`. A gate that attached environments before this version needs that once.
- Console sign-in works on AWS Lambda: the issuer's redirect reaches the browser, and the way back is checked against the address the browser used.
- `baori key:presence` reads the public key of this device from the installed presence helper into the file `baori deploy --presence-key` takes. The trust policy now records where the helper says the key sits, and a key in software is refused for production. An installed helper that others can change is never started.
- The source of a Mac presence helper is in `helpers/presence/mac`: a key in the Secure Enclave that asks for Touch ID or the password of the Mac for each signature and shows what is signed. It is not released yet: it needs Baori's Apple signature first.
- The source of a Linux presence helper is in `helpers/presence/linux`: it signs with the P-256 key in the PIV signature slot of a hardware key, asks the PIN in the window of the system's pinentry for each signature and shows what is signed. Keys with FIDO2 only are refused. It is not released yet.
- The Codex plugin also carries the root files Codex plugins are published with: `plugin.json`, `mcp.json` and `.agents/plugins/marketplace.json`. CI builds the plugin of both hosts from the pinned Paqad and validates each. A plugin carries no guard and no deploy program: when one is needed, one line says to run `npm install baori` in the project.
- `baori make:agent`, `make:step`, `make:tool`, `make:approval`, `make:notification` and `make:event` each write a class that builds as written, and print the lines that put it to use.
- `baori make:channel`, `make:package`, `make:skill` and `stub:publish` write a sending connector, a private package of steps, a versioned skill and your own copies of every template.
- `baori build` puts the text of the skill an AI step names before its prompt, and stops when the file is missing or is another version.
- `baori make:eval` writes an eval case and `baori eval:capture` makes a scrubbed one from a failed run. `baori test --evals --live` scores an agent on its real models, three runs a case, after saying the most it can spend. A start the guard refuses because the project is not set up, such as a missing memory key, ends the measurement and never counts as the agent's refusal. A release stops when a measured score is under its level, or costs over 20 percent more for no better score; an agent with no score only warns.
- An agent now tells people "This is an AI agent, not a person." at the top of its first message, once a conversation, on by default. An approver sees it, and an API answer and a signed delivery carry it as `disclosure`. Turn it off with `compliance.interactsWithPeople: false`, or reword it per language in `baori.config.ts`. It does not by itself make you compliant with any law. An internal note on a Zendesk ticket carries no such sentence and does not count as having told the customer. A message that is too long only with the sentence fails before a person is asked to approve it, and says so. The build also names the writes whose words may reach a person: cancelling a Calendly event, opening a GitHub issue and a Mollie refund.
- `baori release`, with or without `--ci`, takes the environment of the checked out branch or tag from `.baori/config/environments.json` when you give no `--env`, and says which. No match, a name clash or a checkout on no branch and no tag is refused; no branch ever leads to production. The first policy `baori deploy` signs now holds the run limits and reach of that file.
- A person marked `personalData: true` in `config/approvers.ts` corrects a remembered text on the page What Momo learned, after confirming it is them. When the record changed meanwhile, nothing is corrected and the newer text is shown. The mark also lets them show and erase a person's data through the guard; `operator: true` does not.
- When the run database on AWS is waking from an idle pause, a caller waits for it, and by 25 seconds reads a 503 with `"rule":"database-waking"` and `Retry-After: 10`. Nothing was started then, so the same request can be sent again. Pause, Stop and Emergency stop never wait for it.
- A running guard seals new personal fields under a rotated memory key within 5 minutes, with no restart.
- `baori test` and the release gate also run agents that only a schedule or a webhook starts, and no rate limit of the project counts there.
- After a release, `plugin-publish` can push the plugin of each host to its own repository, the Homebrew formula to the tap and Baori's entry to the marketplace. All three are off until the owner turns each on.
- Each runtime package holds a list of what is compiled into the guard and the deploy program, `guard.cdx.json` and `deploy.cdx.json` (CycloneDX 1.6), and the GitHub release carries the lists too. A release without them is refused.
- A live guard sends approval emails itself. With `BAORI_MAIL_LINK_KEY` set, an approval that names your mail connection, such as `mail: true`, emails a link of their own to each approver whose address is in `config/approvers.ts`. The first submit on the page answers and the run goes on; a second records nothing.
- A step that fails with `.orHandOver('finance')` on its line now tells that team, once, also after a resume. With `.orStop(reason)` the run's outcome holds the reason, as `reason` on `RUN_FINISHED`.
- `baori build` refuses a project whose git tracks a real case under `.baori/cases/`, as a release does, and names the file and the fix. The lead follow-up example has a second agent, `lead-list`, that shows a loop over a list.
- A clean-machine check installs and walks the packed release on Linux and macOS before it is published, and again from npm after it.
- An environment now carries the name of the project that made it, and `baori deploy` refuses the environment of another project or application before it writes anything. `--application <name>` gives one application of a company its own environment.
- On AWS each new environment keeps the keys its guard makes in a folder of its own, `baori/keys/<environment id>/`, and only its own role reaches it. Before, the environments of one account and region shared a folder and a second one could not start, and the role of an environment had no right to the keys at all. A deploy never moves the keys of an environment that exists. A guard on AWS whose key folder lacks a key its data was sealed under now refuses to start, as a server guard does, and names the key and what to do: see [docs/drivers/aws.md](docs/drivers/aws.md#the-folder-of-the-servers-keys).
- A location gate gives each location an environment of its own, and answers the secrets path that environment really uses. It checks each image with `BAORI_IMAGE_KEY`: with no key it refuses every deploy as `gate-image-key-missing`, and stop and wake still work.
- `baori deploy --estimate` reads your access and creates nothing. On AWS its basis says that `--lanes` adds no cost.
- A write that was done before a crash is never sent again: the run that comes back takes the kept answer. A write whose answer was lost is asked about once through the `reconcile` of its tool, where one is written, and waits for a person otherwise. While the guard cannot read which writes are still open, the run sends nothing and stays running until it can.
- A run the guard cannot read, such as one of a newer release after a rollback, does not stop the guard from starting. The log names the run.
- A run that reached its budget can be finished as well as raised or stopped: the parked step runs and the run then ends, never above the most its author allowed. The card and the event say what the rest would cost, or why nobody knows. Every parked run now carries a reason code beside its sentence.
- A loop asks again before every page how many items run at once. It halves after a 429 or when the run database is short of connections, and grows back with each clean page. The runtime image sets the pace, the checkpoint and the length of a slice in one file.
- A run history shows one UTC time for each run and who started it. A run is found by its agent as soon as it exists, and every run list answers in UTC.
- An MCP task names the times of its run and ends one hour after the run started, whatever the client asks for. The run stays readable.
- `baori story` and the console refuse to make a story of a run that called a real model.
- Presenter mode takes the sidebar away, also from the Tab key, and works when full screen is refused.
- `baori dev` builds again when you save `baori.config.ts` or a file in `config/` or `entries/`, and starts the guard again on fakes when it has to. Under `--live` it asks you to start it again. The band says Working while dev runs, and the approver it names in its example is one the guard accepts.
- `baori build` refuses a model address the guard would refuse at its start.
- `baori build` says in one line that `compliance.markOutput` does nothing yet.
- `baori create` works from inside a project's `agents/` folder, and a build always names the examples there are.
- `baori release` works with a test key the trust policy does not list yet, and `--ci` asks for `BAORI_RELEASE_LOCK_KEYS` only on the roads that write locks.
- `baori doctor` gives each connector its own help for a test key and says when the account has the wrong shape. A 403 of a vendor that names a missing scope or right is said with that name.
- An erase names the signed release bundle when it alone still holds the person's case.
- A knowledge sync reports a page as deleted only when the set held it.
- A deploy to AWS starts the schedules of the new version by itself: it makes the first call of the function and does not wait for it. A project that has only schedules no longer waits for somebody to call its agent. The warm-up ping is now answered only when the guard serves, and `Driver.Wake` waits for that.
- A release of an emergency stop that was signed before the stop in force began is refused with `gate-request-old`, also when that stop was pressed on the Controls page.
- A stop at a location gate goes before every operation that only waits, so it waits for one operation at most.
- `baori eval:capture` takes personal values out of tuples, records keyed by a name and recursive shapes too, and refuses a run that comes without the input schema of its plan.
- `baori test --evals` stops with `eval-run-not-started` when the guard cannot start a run. Such a failure no longer counts as the refusal a case expects.
- A case whose input the agent does not take stops `baori test` and the release gate with `eval-input-refused`. It counted as a refusal, so such a case or attack could pass with no agent run. An attack now goes only into text fields that may hold it. A frozen case that passed only because the schema refused its attacks now fails: let the agent refuse them.
- `baori eval:capture` makes its made-up values fit the input schema, and names each field you still have to fill in.

### When you upgrade

Do these once. Each is needed only where it says.

- **An environment deployed before this version**, on any target: its next `baori deploy` is refused as `deploy-environment-unclaimed`. If it is yours, run the same command once with `--claim-environment`. Its id, runs and secrets stay.
- **An existing AWS install:** grant the policies again, from `go run ./cmd/awspolicy` as [docs/drivers/aws.md](docs/drivers/aws.md#emergency-stop) says: the scoped policy and the permissions boundary. Until then a deploy names the rights it lacks, an emergency stop cannot lower the capacity from the function, and setting how the run database rests is refused.
- **An AWS environment deployed before this version whose guard cannot open its key store:** one whose function runs as the environment's own role, or a second one in the same account and region. Add `BAORI_KEYS_PATH` with the value `baori/keys/<environment id>` to its function, then deploy a new image, as [docs/drivers/aws.md](docs/drivers/aws.md#after-an-upgrade) says. An environment that has served needs nothing, and must not get the setting.
- **A location gate that attached environments before this version:** a present person sends `egret_access.restore` once. Until then every operation of Egret's key is refused there, the emergency stop included. A person's own stop works. Attach each environment again too, so its runs are told when a release is pulled.
- **A location gate that attached a test environment before this version:** a present person signs one attach of it that says `production: false`. Until then it counts as production, so Egret may not remove it and a key without a present person may ask nothing there.
- **A location gate on AWS:** set `BAORI_IMAGE_KEY`, or every deploy at the gate is refused.
- **A project whose step names a skill:** the file `app/<module>/skills/<name>/SKILL.md` must exist, or the build stops and names it.

## 0.1.1, 17 December 2026

The first release on npm: 42 packages, each with provenance. Its public install fails, because `@baori/contract`, `@baori/view` and `@baori/tokens` are not on npm. Use 0.1.2 or later, or [try it from a clone](README.md#try-it-from-a-clone).
