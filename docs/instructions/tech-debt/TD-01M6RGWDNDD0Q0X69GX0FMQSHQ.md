---
id: "TD-01M6RGWDNDD0Q0X69GX0FMQSHQ"
title: "Existing rule scripts swallow read and parse errors, so an unreadable file counts as no findings"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - ".paqad/scripts/rules/baori/constitution/002-no-model-sdk.mjs"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T13:31:01.139Z"
reopened_at: null
issue: null
closed_reason: "Fixed in the commit 'A read or parse failure stops a rule script, never a pass': every read catch in baori and coding scripts passes only ENOENT, a walked example or schema that does not parse is a finding, typescript that cannot load exits non-zero, and a TypeScript file that does not parse is a finding. test/rule-unreadable-files.test.ts proves each over a temporary project and failed 59 of its tests on the old scripts. writing/002 and git/001 keep their catch: any failure there is already a finding. A YAML example is read as text, not parsed, so it has no parse to fail."
---

## What

The rule scripts under `.paqad/scripts/rules/baori/` still hold catches that carry on. The spec's AC-6 says a script that cannot parse a file never counts as no findings, and the react scripts follow it. `npm run rules` now fails on any script stderr, and these catches write none, so they stay silent.

Fixed, each with a fail fixture and a case in `test/rule-unreadable-files.test.ts`: a JSON file that does not parse is now a finding in contract/001, contract/002, contract/004, framework-surface/001, framework-surface/002, constitution/002, testing/001, testing/002, go/005, typescript/001 and typescript/006.

Still open, because a fixture cannot prove them:

- Files walked by folder, where one bad file in a fixture side would hide every other case on that side: contract/003-enums-in-examples.mjs lines 36, 37 and 58, constitution/003-contract-generated-types.mjs line 39.
- typescript that fails to load, which leaves the script with no files to judge and no finding: typescript/002-named-exports.mjs line 36, typescript/003-node-prefix.mjs line 25, typescript/004-import-groups.mjs line 26, typescript/005-env-in-config.mjs line 22, typescript/007-eslint-disable-form.mjs line 26, code-shape/001-no-code-comments-ts.mjs line 43.
- A read of a listed file or folder that fails, which a fixture cannot arrange and which is also how a deleted path looks in a changed-file run: contract/001 line 20, contract/002 line 46, contract/003 lines 16 and 17, contract/004 line 21, go/001 line 27, go/002 line 57, go/003 line 31, go/004 lines 31 and 54, go/005 line 27, framework-surface/001 lines 14 and 20, framework-surface/002 line 18, typescript/001 line 61, typescript/002 line 58, typescript/003 line 60, typescript/004 line 45, typescript/005 line 60, typescript/006 line 24, typescript/007 line 67, security-by-default/001 line 42, naming-grammar/001 line 19, naming-grammar/002 line 19, constitution/001 line 20, constitution/002 line 34, constitution/003 lines 17 and 38, constitution/004 line 18, testing/001 lines 27 and 44, testing/002 line 37, testing/003 line 35, testing/004 line 51, testing/005 line 48, testing/006 line 43, code-shape/001 line 110, code-shape/002 line 116, code-shape/003 lines 26 and 35, code-shape/004 line 31, code-shape/005 line 52, writing/001 line 25, writing/003 line 69. writing/002 line 31 is not a gap: its catch reports the missing README.

## Follow-up

Prove the folder-walking ones with a test over a temporary project, not a fixture. Exit non-zero when typescript cannot load. Narrow each read catch to a missing file, so any other read error exits non-zero with the file named.
