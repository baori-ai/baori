# Writing

Rules for READMEs, guides, error sentences and commit messages, on top of the shared content rules and the em dash rule (RL-3a5b). Baori is taught warmly and claims only what its tests prove.

<!-- trigger: ** -->

- MUST NOT write an issue or pull request number (`#123`) in code, tests or docs; that history lives in git and the tracker. <!-- @rule RL-8b44 -->
- Every package has a `README.md` with how to install it, one example and a link to its docs. <!-- @rule RL-bd6f -->
- A decision is one dated entry in `docs/decisions-during-build.md`, with the status accepted, superseded or rejected. An entry is superseded by a new one, never edited. <!-- @rule RL-4cf0 -->
- MUST NOT use "simply", "just", "easy" or "obviously" in docs, guides or messages. <!-- @rule RL-323a -->
- MUST NOT call Baori, an agent or a release "compliant" or "certified" in public wording; say "evidence for your controls" and name what the evidence shows. <!-- @rule RL-8186 -->
- A claim in public wording (a speed, a guarantee, "exactly one effect") is made only once the test that proves it passes, and names that test. <!-- @rule RL-62b0 -->
- Every TypeScript example in a package README or guide compiles against the current packages, checked in the gate. <!-- @rule RL-5a29 -->
