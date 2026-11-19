import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const guard = 'cmd/guard/'
const scale = 'cmd/guard/scale/'
const loop = 'internal/engine/loop/'
const slice = 'internal/engine/slice/'

/** The one guard test that runs every scale check an honest agent can run, proving AC-18 and AC-28 both. */
const honestAgent = `${guard}TestAC17AC18AnHonestAgentPassesEveryScaleCheckItCanRunOnOneServerAndSaysWhyTheRestAreSkipped`

void test(
  'AC-17: acceptance 4 through guard scale, tiny pages and shuffled lanes match the in-order run within 300 seconds (200 items in CI, BAORI_SCALE_ITEMS=10000 for the full run)',
  goProof(
    `${guard}TestAC17Acceptance4AnEachWithTinyPagesInShuffledLanesMatchesTheInOrderRunWithinTheTimeLimit`,
    `${scale}TestAC17TheScaleChecksFailARunThatDidNotEndOrTookTooLong`,
    'internal/engine/loop/paged/TestAC17AGuardPageSizeIsSentOnlyToAToolThatDeclaresAPageSizeField',
  ),
)
void test(
  'AC-18: the scale mode reports acceptance 4, 5, 6, 7, 8, 16 and 20 as pass, fail or skipped with a reason on one server',
  goProof(
    honestAgent,
    `${guard}TestAC18AnAgentWithNoLoopIsSkippedWithItsReasonAndBadInputsAreRefused`,
    `${guard}TestAC18AGuardThatCannotStartFailsAcceptance4WithItsSentence`,
    `${scale}TestAC17AcceptanceSixAndSevenAreSkippedWithoutAKillMidBatchOrAnOutsideActionBeforeIt`,
  ),
)
void test(
  'AC-26: an each whose items secretly depend on each other fails shuffled in lanes, naming the loop (acceptance 16)',
  goProof(
    `${guard}TestAC26AnEachWhoseItemsSecretlyDependOnEachOtherFailsShuffledNamingTheLoop`,
    `${loop}TestAC26ShuffledLanesKeepResultsInItemOrderAndShowAHiddenDependency`,
    `${slice}TestAC26ShuffledLanesStartEveryItemOnceInAnOrderTheSeedRepeats`,
    `${slice}TestAC26LanesNamedReadsPolicyInOrderAndShuffledAndRefusesAnythingElse`,
  ),
)
void test(
  'AC-27: a ticket answer given early and twice is applied once, and a lost early answer fails (acceptance 16)',
  goProof(`${scale}TestAC27ATicketAnswerGivenEarlyAndTwiceIsAppliedOnceAndALostOneFails`),
)
void test(
  'AC-28: a loop whose items do not come from a connector read tool warns naming it and what it reads, and still passes',
  goProof(
    `${scale}TestAC28ALoopWhoseItemsDoNotComeFromAConnectorReadToolWarnsNamingItAndWhatItReads`,
    `${scale}TestAC28AStepNearItsCeilingWarnsNamingItWithoutClaimingARead`,
    honestAgent,
  ),
)
void test(
  'AC-29: a loop that sends an outside action twice after a forced restart fails naming the action (acceptance 16)',
  goProof(`${scale}TestAC29ALoopThatSendsAnOutsideActionTwiceAfterARestartFailsNamingTheAction`),
)
