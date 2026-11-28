// Each branch of a parallel group in its own Lambda invocation, under the 2026-11-28 rulings OQ-A, OQ-C and OQ-D of
// change 01M8HT3D7RWRDKE506V8H6E9JV; a server with no invocation seam keeps one process. Proven by the Go tests named
// below and by the closed branch debt entry.
// @obligation AC-10
// @obligation AC-11
// @obligation AC-12
// @obligation AC-13
// @obligation AC-14
// @obligation AC-15
// @obligation AC-16
// @obligation SV-20
// @obligation SV-21
// @obligation SV-22
// @obligation SV-23
// @obligation SV-24
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const engine = 'internal/engine/'
const split = 'internal/engine/split/'
const groups = 'internal/engine/groupsplit/'

// @obligation AC-10
// @obligation SV-20
void test(
  'AC-10: a server with no invocation seam keeps every parallel branch in one process',
  goProof(`${split}TestAC65ParallelBranchesStayInOneProcessOnAServer`),
)
// @obligation AC-11
// @obligation SV-21
void test(
  'AC-11: each branch without a saved end is armed as its own branch wake and the parent pauses with its lease freed',
  goProof(
    `${engine}TestAC11EachBranchIsArmedAsItsOwnBranchWakeAndTheParentPausesWithItsLeaseFreed`,
    `${split}TestAC12WithTheSeamZeroAndOneStayAndAtMostSixteenBranchesGetTheirOwnInvocation`,
  ),
)
// @obligation AC-12
// @obligation SV-21
void test(
  'AC-12: with the seam 0 and 1 branches keep one process, 16 all go away and the 17th runs in the parent',
  goProof(
    `${split}TestAC12WithTheSeamZeroAndOneStayAndAtMostSixteenBranchesGetTheirOwnInvocation`,
    `${engine}TestAC12OneBranchStaysSixteenGoAwayAndTheSeventeenthRunsInTheParent`,
  ),
)
// @obligation AC-13
// @obligation SV-22
void test(
  'AC-13: a branch invocation drives only its own child, the last to end arms one continue wake and none reruns',
  goProof(
    `${engine}TestAC13ABranchInvocationDrivesOnlyItsOwnChildAndTheLastToEndArmsOneContinueWake`,
    `${engine}TestAC13TwoLastBranchesEndingAtOnceArmExactlyOneContinueWake`,
  ),
)
// @obligation AC-14
// @obligation SV-23
void test(
  'AC-14: a duplicate branch wake changes nothing, a failure stops siblings at the next child, a gate holder goes on',
  goProof(
    `${engine}TestAC14ADuplicateBranchWakeChangesNothing`,
    `${engine}TestAC14TwoDeliveriesOfOneBranchWakeAtOnceDriveTheBranchOnce`,
    `${engine}TestAC14AGroupEnteredAgainArmsNoBranchArmedBefore`,
    `${engine}TestAC14ARequiredBranchFailureStopsItsSiblingAtTheNextChildBoundaryAndFailsTheGroup`,
    `${engine}TestAC14AGateHolderIsNotCancelledByABranchThatFailedAway`,
    `${groups}TestAC14AChildBoundaryStopsWhenASiblingBranchEndedTheGroup`,
  ),
)
// @obligation AC-15
// @obligation SV-23
void test(
  'AC-15: a branch wake naming another run or workspace is refused',
  goProof(`${engine}TestAC15ABranchPayloadNamingAnotherRunOrWorkspaceIsRefused`),
)

const read = (file: string): string => readFileSync(`${root}${file}`, 'utf8')

// @obligation AC-16
// @obligation SV-24
void test('AC-16: the branch debt entry is closed citing the ruling that cites OQ11', () => {
  const entry = read('docs/instructions/tech-debt/TD-01M7RJKX75YT0FHAH0CJG0KV90.md')
  assert.match(entry, /status: "closed"/u)
  assert.ok(
    entry.includes(
      'the 2026-11-28 ruling OQ-A of change 01M8HT3D7RWRDKE506V8H6E9JV, which cites OQ11, decisions:2004 (Q-B2-c) and Q7',
    ),
  )
})
// @obligation AC-16
// @obligation SV-24
void test(
  'AC-16: the Go proof reads the closed branch entry',
  goProof(`${engine}TestAC16TheBranchEntryIsClosedCitingTheRulingThatCitesOQ11`),
)
