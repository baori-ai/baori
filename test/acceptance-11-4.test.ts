// @obligation AC-142
/**
 * Tests 1 to 21 and 27 to 30 of section 11.4 of docs/design/remaining-build.md, each with the tests that prove it.
 * This file proves existence only: that every number names a test that is there, by its exact title. It runs none of
 * them and says nothing about whether they pass; their own suites do.
 */
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')

/** A proof: the file that holds the test, and its exact title, or the name of a Go test. */
type Proof = readonly [file: string, title: string]

const emulator = 'runtime/internal/drivers/aws/emulator/emulator_dockerproofs_test.go'

const proofs: Readonly<Record<number, readonly Proof[]>> = {
  1: [
    [
      'test/slow-tool-acceptance.test.ts',
      'AC-114: a run parked by one guard process is finished from its ticket by a fresh one on the same file',
    ],
  ],
  2: [
    [
      'test/slow-tool-acceptance.test.ts',
      'AC-118: the first accepted answer is the untrusted output, a second changes nothing, an early one is held',
    ],
    [
      'test/front-desk-acceptance.test.ts',
      'AC-16: many senders of one answer at once apply it exactly once (acceptance test 2)',
    ],
  ],
  3: [
    [
      'test/deadline-acceptance.test.ts',
      'AC-27: test 3 of section 11.4, a lost answer on .tries(n) retries with a fresh deadline and with no handling fails',
    ],
  ],
  4: [
    [
      'test/scale-acceptance.test.ts',
      'AC-17: acceptance 4 through guard scale, tiny pages and shuffled lanes match the in-order run within 300 seconds (200 items in CI, BAORI_SCALE_ITEMS=10000 for the full run)',
    ],
  ],
  5: [
    [
      'test/loops-acceptance.test.ts',
      'AC-21: a reduce loop and a list walk that is not an each never run two items at once (acceptance 5)',
    ],
  ],
  6: [
    [
      'test/loops-acceptance.test.ts',
      'AC-33 AC-3: a crash mid-batch in a loop creates no outside record twice (acceptance 6)',
    ],
  ],
  7: [
    [
      'test/loops-acceptance.test.ts',
      'AC-4 AC-1: a two-day loop on the embedded file continues from its last checkpoint after the guard is killed (acceptance 7)',
    ],
  ],
  8: [
    [
      'test/run-folder-acceptance.test.ts',
      'AC-11 AC-12: the guard regenerates INDEX.md from the run database as the run moves on, with per-step indexes for big runs (acceptance 8)',
    ],
  ],
  9: [
    [
      'test/front-desk-acceptance.test.ts',
      'AC-3: an item is read only before its expiry on every backend (acceptance test 9)',
    ],
    [
      'test/front-desk-acceptance.test.ts',
      'AC-4: the run database wins over a card, and a moved note leaves the desk (acceptance test 9)',
    ],
  ],
  10: [
    [
      'test/run-folder-acceptance.test.ts',
      'AC-8: subject:erase reaches run folders and index lines beside records, memory and knowledge (acceptance 10)',
    ],
    [
      'test/front-desk-acceptance.test.ts',
      'AC-14: erasure removes the status card and the approval copy (acceptance test 10, front desk part)',
    ],
  ],
  11: [
    [
      'test/secrets-acceptance.test.ts',
      'AC-35: acceptance test 11, a rotated model key and memory key in the file source are used after 5 minutes',
    ],
    [
      'test/sleeping-database-go-proof.test.ts',
      'AC-139: two running guards seal under a rotated memory key within 5 minutes with no restart, and find the same subject',
    ],
  ],
  12: [
    [
      'packages/baori/test/build-image-acceptance.test.ts',
      'AC-4: baori build --image refuses an image that bundles model weights',
    ],
    [
      'packages/baori/test/build-image-acceptance.test.ts',
      'AC-5: baori build --image warns when the image is over the ceiling',
    ],
  ],
  13: [[emulator, 'TestDeployTargetAwsAcceptance13']],
  14: [
    ['test/pause-stop-acceptance.test.ts', 'AC-16: every cell of the B7 table behaves as ruled'],
    [
      'test/pause-stop-acceptance.test.ts',
      'AC-16: a guard applies all three controls through the console API with no call out to Egret',
    ],
  ],
  15: [
    ['runtime/internal/server/callers_wait_test.go', 'TestNoCallerTimesOutSilently'],
    [
      'test/guard-findings-go-proof.test.ts',
      'AC-21: a run past the wait cap is followed by polling alone to its output (acceptance test 15)',
    ],
  ],
  16: [
    [
      'test/scale-acceptance.test.ts',
      'AC-26: an each whose items secretly depend on each other fails shuffled in lanes, naming the loop (acceptance 16)',
    ],
    [
      'test/scale-acceptance.test.ts',
      'AC-27: a ticket answer given early and twice is applied once, and a lost early answer fails (acceptance 16)',
    ],
    [
      'test/scale-acceptance.test.ts',
      'AC-29: a loop that sends an outside action twice after a forced restart fails naming the action (acceptance 16)',
    ],
  ],
  17: [[emulator, 'TestB9aWakesFireWithProcessStopped']],
  18: [
    [
      'test/month-spend-acceptance.test.ts',
      'AC-65: 200 parallel reservations never overspend one month budget, kept in the run database across a restart',
    ],
  ],
  19: [
    [
      'runtime/internal/store/dataapi/conformance_test.go',
      'TestAC2TheDataAPIStorePassesTheConformanceHarnessAndEveryTableSuite',
    ],
    [
      'runtime/internal/store/dataapi/resume_first_test.go',
      'TestAC140TheFirstRequestOfAPausedClusterIsAnsweredForRecallSearchAndRemember',
    ],
  ],
  20: [
    [
      'test/sync-run-acceptance.test.ts',
      'AC-6: acceptance 20, a sync over a large test source runs as a for each run with checkpoints, survives a forced restart of the guard and shows on the living view with its budget line',
    ],
  ],
  21: [
    [
      'test/memory-knowledge-guard-acceptance.test.ts',
      'AC-44: knowledge guard check 12, a changed embedding model without a planned re-read is refused',
    ],
    [
      'test/memory-knowledge-guard-acceptance.test.ts',
      'AC-47: knowledge guard check 15, shaping off gives the unshaped passages within budget',
    ],
    [
      'test/personal-data-acceptance.test.ts',
      'AC-36: correct replaces a memory record, keeps no old value in the record or its kept versions and gives the same result twice',
    ],
    [
      'test/personal-data-acceptance.test.ts',
      'AC-143: a marked person corrects a record after a fresh step-up, and every other try changes nothing',
    ],
    [
      'packages/view/test/page-correct-record.test.ts',
      'AC-143: the old text stands beside a labelled field, and a correction sends both texts',
    ],
  ],
  27: [
    [
      'test/learning-hooks-acceptance.test.ts',
      'AC-30: a waiting memory entry and a waiting knowledge entry are unreadable on every read path of both stores',
    ],
    [
      'test/learning-hooks-acceptance.test.ts',
      'AC-35: undo of version 3 writes the body of version 2 as version 4 and deletes nothing',
    ],
  ],
  28: [
    [
      'test/momo-acceptance-go-proof.test.ts',
      'AC-142: test 28 of section 11.4, 8 of 10 approved lessons go live after the checks and an agent lesson leaves as a ticket with its cases',
    ],
  ],
  29: [
    [
      'test/momo-acceptance-go-proof.test.ts',
      'AC-142: test 29 of section 11.4, no lesson names a person and none widens a permission or budget',
    ],
  ],
  30: [
    [
      'test/brain-picture-acceptance.test.ts',
      'AC-90: a signup filed from Stripe and the same email from HubSpot make one thing with both keys',
    ],
    [
      'test/brain-picture-acceptance.test.ts',
      'AC-94: a held thing is flagged stuck once at exactly its stuck age on the engine clock',
    ],
    [
      'test/brain-picture-acceptance.test.ts',
      'AC-95: a happening no agent handles is counted once and nothing crossing to Egret carries content',
    ],
  ],
}

const NUMBERS = [...Array.from({ length: 21 }, (_, at) => at + 1), 27, 28, 29, 30]

const read = (file: string): string => readFileSync(join(root, file), 'utf8')

/** Whether a source declares a test of exactly this title: a node test, or a Go test function. */
function declares(file: string, source: string, title: string): boolean {
  if (file.endsWith('.go')) return source.includes(`\nfunc ${title}(t *testing.T) {`)
  const titles = [...source.matchAll(/(?<![\w.])test\(\s*(['"`])((?:\\.|(?!\1)[^\\])*)\1/gsu)]
  return titles.some((match) => match[2] === title)
}

void test('AC-142: every number of section 11.4 names tests that exist by their exact title', () => {
  assert.deepEqual(Object.keys(proofs).map(Number), NUMBERS)
  const section = read('docs/design/remaining-build.md').split('### 11.4 Acceptance tests')[1] ?? ''
  for (const number of NUMBERS) {
    assert.match(
      section,
      new RegExp(`^${String(number)}\\. `, 'mu'),
      `11.4 has no test ${String(number)}`,
    )
    const named = proofs[number] ?? []
    assert.ok(named.length > 0, `11.4 number ${String(number)} names no test`)
    for (const [file, title] of named)
      assert.ok(
        declares(file, read(file), title),
        `11.4 number ${String(number)}: ${file} has no test "${title}"`,
      )
  }
})

void test('AC-142: a renamed test is no longer found', () => {
  for (const named of Object.values(proofs))
    for (const [file, title] of named) {
      const renamed = read(file).replaceAll(title, `${title.slice(0, -1)}~`)
      assert.ok(
        !declares(file, renamed, title),
        `${file}: "${title}" is found after it was renamed`,
      )
    }
})
