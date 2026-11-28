// Groups split for time at their own child step boundaries (chief ruling OQ10) and, on a server, parallel branches stay
// in one process (ruling OQ-A of change 01M8HT3D7RWRDKE506V8H6E9JV, which supersedes OQ11), proven by the Go tests
// named below.
// @obligation AC-27
// @obligation AC-28
// @obligation AC-29
// @obligation LW-09
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = 'internal/engine/'
const groups = 'internal/engine/groupsplit/'

void test(
  'AC-27: a forEach split at its second child resumes without rerunning the first and matches an unsplit run',
  goProof(
    `${engine}TestAC27AForEachSplitAtItsChildBoundaryResumesWithoutRerunningAndMatchesAnUnsplitRun`,
    `${groups}TestAC27AChildStartsFirstOrWithAMinuteLeft`,
    `${groups}TestAC27StepsRunOneAtATimeAndStopAtTheSplitOrAnEnding`,
  ),
)
void test(
  'AC-28: a parallel group splits only with no branch in flight and its children saved, and a duplicate continue wake does nothing',
  goProof(
    `${engine}TestAC28AParallelGroupSplitsOnlyWithNoBranchInFlightAndADuplicateContinueWakeDoesNothing`,
    `${groups}TestAC28OnlyTheOutermostGroupArmsTheContinueWake`,
    `${groups}TestAC28FirstKeepsTheFirstEndingOfChildrenRunningAtOnce`,
  ),
)
void test(
  'AC-29: split.Branches and TestAC65 keep a server in one process and the branch entry cites the ruling that cites OQ11',
  goProof(
    'internal/engine/split/TestAC65ParallelBranchesStayInOneProcessOnAServer',
    `${engine}TestAC29BranchesStayInOneProcessOnAServerAndTheGroupEntryIsClosedByOQ10`,
    `${engine}TestAC16TheBranchEntryIsClosedCitingTheRulingThatCitesOQ11`,
  ),
)
