import { test } from 'node:test'

import { goProofsBy } from './go-proofs/proof-tests.js'

const guard = 'cmd/guard/'
const loop = 'internal/engine/loop/'
const slice = 'internal/engine/slice/'

const proved = goProofsBy({
  'AC-17': [
    `${guard}TestAC17Acceptance4AnEachWithTinyPagesInShuffledLanesMatchesTheInOrderRunWithinTheTimeLimit`,
    `${guard}TestAC17TheScaleChecksFailARunThatDidNotEndOrTookTooLong`,
    'internal/engine/loop/paged/TestAC17AGuardPageSizeIsSentOnlyToAToolThatDeclaresAPageSizeField',
  ],
  'AC-18': [
    `${guard}TestAC17AC18AnHonestAgentPassesEveryScaleCheckItCanRunOnOneServerAndSaysWhyTheRestAreSkipped`,
    `${guard}TestAC18AnAgentWithNoLoopIsSkippedWithItsReasonAndBadInputsAreRefused`,
    `${guard}TestAC18AGuardThatCannotStartFailsAcceptance4WithItsSentence`,
    `${guard}TestAC17AcceptanceSixAndSevenAreSkippedWithoutAKillMidBatchOrAnOutsideActionBeforeIt`,
  ],
  'AC-26': [
    `${guard}TestAC26AnEachWhoseItemsSecretlyDependOnEachOtherFailsShuffledNamingTheLoop`,
    `${loop}TestAC26ShuffledLanesKeepResultsInItemOrderAndShowAHiddenDependency`,
    `${slice}TestAC26ShuffledLanesStartEveryItemOnceInAnOrderTheSeedRepeats`,
    `${slice}TestAC26LanesNamedReadsPolicyInOrderAndShuffledAndRefusesAnythingElse`,
  ],
  'AC-27': `${guard}TestAC27ATicketAnswerGivenEarlyAndTwiceIsAppliedOnceAndALostOneFails`,
  'AC-28': [
    `${guard}TestAC28ALoopWhoseItemsDoNotComeFromAConnectorReadToolWarnsNamingItAndWhatItReads`,
    `${guard}TestAC28AStepNearItsCeilingWarnsNamingItWithoutClaimingARead`,
    `${guard}TestAC17AC18AnHonestAgentPassesEveryScaleCheckItCanRunOnOneServerAndSaysWhyTheRestAreSkipped`,
  ],
  'AC-29': `${guard}TestAC29ALoopThatSendsAnOutsideActionTwiceAfterARestartFailsNamingTheAction`,
})

void test(
  'AC-17: acceptance 4 through guard scale, tiny pages and shuffled lanes match the in-order run within 300 seconds (200 items in CI, BAORI_SCALE_ITEMS=10000 for the full run)',
  proved('AC-17'),
)
void test(
  'AC-18: the scale mode reports acceptance 4, 5, 6, 7, 8, 16 and 20 as pass, fail or skipped with a reason on one server',
  proved('AC-18'),
)
void test(
  'AC-26: an each whose items secretly depend on each other fails shuffled in lanes, naming the loop (acceptance 16)',
  proved('AC-26'),
)
void test(
  'AC-27: a ticket answer given early and twice is applied once, and a lost early answer fails (acceptance 16)',
  proved('AC-27'),
)
void test(
  'AC-28: a loop whose items do not come from a connector read tool warns naming it and what it reads, and still passes',
  proved('AC-28'),
)
void test(
  'AC-29: a loop that sends an outside action twice after a forced restart fails naming the action (acceptance 16)',
  proved('AC-29'),
)
