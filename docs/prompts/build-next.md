# The reusable build prompt

**What this is:** the one prompt for building Baori's next item. It is the same every time, so nobody writes a build prompt by hand. It points at the progress tracker, the specifications and the owner's rulings, says how the next item is chosen, and what a finished item leaves behind.

**What it is not:** it does not say how to work. The working method is Paqad's flow in this repository (`CLAUDE.md`, `AGENTS.md`).

---

Build the next item of Baori's remaining build: one item, in one pull request.

## Start of every session

1. **Start from green.** Pull `main`, install, and run the whole gate before any new code: `npm test` and the pre-push jobs of `lefthook.yml` (`npm run rules`, `npm run test:go`, `npm run listing:check`, `npm run knip`, `npm run duplicates`, `golangci-lint` on new code). A failure is fixed first, with a test that fails before the fix. A failure that is not this item's to fix is recorded as tech debt with its ID and named in `docs/progress.md`.
2. **Read where the build stands:** [`docs/progress.md`](../progress.md).

## Where to look

| What                                                  | Where                                                                                                 |
| ----------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| Where the build stands, what is next, what is blocked | [`docs/progress.md`](../progress.md)                                                                  |
| What Baori is and must do                             | [`docs/requirements.md`](../requirements.md) (version 1.4; section 20 for AI First)                   |
| The launch items                                      | [`docs/launch-scope.md`](../launch-scope.md) (L1 to L20)                                              |
| Phases A to E and H, the words, the tests             | [`docs/design/remaining-build.md`](../design/remaining-build.md): sections 0, 2 and 3 for every item  |
| Phase I, AI First                                     | [`docs/design/ai-first.md`](../design/ai-first.md): sections 0, 1 and 2 for every item, plus the item |
| The owner's rulings made while building               | [`docs/decisions-during-build.md`](../decisions-during-build.md)                                      |
| The rules, as scripts                                 | `docs/instructions/rules/` and `npm run rules`                                                        |

## Which item is next

- **An item marked In progress** in `docs/progress.md` is finished first.
- Otherwise take the **first item marked Not started whose "Needs" are all Built**, in this order: Phase I foundations (I1 to I4), then the rest of Phase I in the order of `ai-first.md` section 3, then any open item of the earlier phases. The owner may name another item; their word wins.
- **An item that waits on something outside this repository** (an External dependency, an open question of `ai-first.md` section 6, a spike that has not run) is marked **Blocked** in `docs/progress.md` with what it waits on, and the next item takes its place. Never decide an open question yourself: ask Haider.
- **One item per pull request.** An item too big for one pull request is split along its _Done when_ checks, and each part names the item it belongs to.

## Before any code

Write down, in the pull request description:

1. **The goal** of the item in one sentence, from its _Goal_ line.
2. **The decisions that apply,** by their marks (AF-D numbers, the dated rulings, the decisions-log IDs).
3. **What it touches:** packages, runtime packages, schemas, the files it is expected to create.
4. **What must be refused:** every case, as a list of test names. These tests are written first and fail before the change.
5. **Done when:** copied from the item.
6. **Out of scope:** what this item does not touch, including anything owned by an External repository.

## Rules while building

- **Read before you build.** Every item says _Today_; check it against the code (**CHECK IN REPOSITORY**) and build only what is missing.
- **Never invent a host or provider fact.** A **VERIFY** mark is checked against the current official documentation first, and the answer is written into `docs/decisions-during-build.md`.
- **House style:** no em dashes anywhere (code, comments, docs, errors, commit messages); none of the filler words rule RL-323a bans; no issue or pull request numbers in code, tests or docs; error messages are sentences that say the fix; the words of `remaining-build.md` section 3 and `ai-first.md` section 2, exactly.
- **Contracts first:** a file or message crossing a product or machine boundary has its schema in `@baori/contract`, with pass and fail fixtures, before code writes it.
- **Never cross the line** of `ai-first.md` section 1: no call from the laptop to any Eliyce server; no import or call of Paqad or Egret at runtime; no write in `.paqad/` or `.egret/` after a project is created; no key material, sign-in code or fingerprint through the AI.
- **A builder choice** is made and recorded with its reason in `docs/decisions-during-build.md`; a ruling is never edited, only superseded.

## When the item is done

1. Its _Done when_ checks pass, and the whole gate is green.
2. **`docs/progress.md` is updated in the same pull request:** the item's status, the date, and the source (the test names or the decisions-log entry that proves it). Items that waited on it are re-checked.
3. The item's _Today_ line in its design document is updated to say what is built, with the change ID.
4. Any document that now says something untrue is corrected in the same pull request.
5. The pull request names the item, links its section, and lists what is left if it is a part.
