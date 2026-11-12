import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const approvers = 'internal/approvers/'
const channels = 'internal/channels/'
const conformance = 'internal/channels/channeltest/'
const slack = 'internal/channels/slack/'
const engine = 'internal/engine/'
const server = 'internal/server/'
const guard = 'cmd/guard/'

const refusedPress = `${server}TestARefusedPressRecordsNothingAndRepliesOnlyToThePresser`
const secondPress = `${server}TestAC8ASecondPressOfTheSameButtonChangesNothing`
const starter = `${server}TestAC6TheRunsOwnStarterIsRefusedInTheStyleOfIneligible`
const deadline = `${server}TestAC16APressAtTheDeadlineIsLateAndOneTickBeforeCounts`
const nudges = `${server}TestAC11RemindersAndEscalationPostInTheThreadOnce`
const materialEdit = `${server}TestAC10AMaterialEditVoidsTheCardAndPostsANewOne`

void test(
  'AC-2: a card posts and a signed approve resumes the run',
  goProof(
    `${server}TestAC2ACardPostsAndASignedApproveResumesTheRun`,
    `${engine}TestAC2TheEngineTellsTheChannelsAndWritesWhatTheyDid`,
  ),
)
void test(
  'AC-3: the change modal approves a different amount',
  goProof(
    `${server}TestAC3TheChangeModalApprovesADifferentAmount`,
    `${channels}TestAC3AChangedValueShowsBothAndAnEqualOneDoesNot`,
  ),
)
void test(
  'AC-4: a press from an unmapped person is refused',
  goProof(refusedPress, `${approvers}TestLookupMapsOnlyAnExactUserID`),
)
void test(
  'AC-5: a verified identity is judged as an approver',
  goProof(
    refusedPress,
    `${approvers}TestSlotJudgesAVerifiedIdentity`,
    `${engine}TestAC9AVerifiedAnswerTakesTheSameStorePath`,
  ),
)
void test('AC-6: the runs own starter is refused', goProof(starter))
void test(
  'AC-7: one identity in Slack and the console counts once',
  goProof(`${server}TestAC7OneIdentityInSlackAndTheConsoleCountsOnce`),
)
void test('AC-8: a second press of the same button changes nothing', goProof(secondPress))
void test(
  'AC-9: a verified answer takes the same store path',
  goProof(deadline, `${engine}TestAC9AVerifiedAnswerTakesTheSameStorePath`),
)
void test(
  'AC-10: a card lives through progress, replacement, nudges and expiry',
  goProof(
    materialEdit,
    `${channels}TestAC10ACardLivesThroughProgressReplacementNudgesAndExpiry`,
    `${slack}TestAC10ACardOfTwoApprovalsShowsItsProgress`,
  ),
)
void test('AC-11: reminders and escalation post in the thread once', goProof(nudges))
void test(
  'AC-12: no token or secret in events, cards or logs',
  goProof(`${server}TestAC12NoTokenOrSecretInEventsCardsOrLogs`),
)
void test(
  'AC-14: the acknowledgement comes before the engine answers',
  goProof(`${channels}TestAC14TheAcknowledgementComesBeforeTheEngineAnswers`),
)
void test(
  'AC-15: a press that does not verify reaches nothing',
  goProof(
    `${server}TestAC15APressThatDoesNotVerifyReachesNothing`,
    `${server}TestAC15AnAnswersRouteNeedsAChannelAndAPressNeedsFakes`,
    `${slack}TestAC15AFixturePressIsSignedAsSlackSignsIt`,
  ),
)
void test('AC-16: a press at the deadline is late', goProof(deadline))
void test(
  'AC-17: the console meets the same deadline',
  goProof(`${server}TestAC17TheConsoleMeetsTheSameDeadline`),
)
void test(
  'AC-18: two answers at once record exactly one',
  goProof(`${server}TestAC18TwoAnswersAtOnceRecordExactlyOne`),
)
void test(
  'AC-19: a change outside what may change is refused',
  goProof(
    `${server}TestAC19AChangeOutsideWhatMayChangeIsRefusedServerSide`,
    `${channels}TestAC19ASubmitIsReadAsTheTypeItChanges`,
    `${channels}TestAC19EachFieldOfAChangeIsJudgedAlone`,
    `${slack}TestAC19ASubmissionCarriesEveryFieldItHolds`,
  ),
)
void test(
  'AC-20: a failed post retries or stops and the console still answers',
  goProof(
    `${server}TestAC20AFailedPostRetriesOrStopsAndTheConsoleStillAnswers`,
    `${server}TestAC20AStalledPostNeverHoldsAConsoleAnswerAndShutdownStopsIt`,
    `${channels}TestAC20AFailureIsNamedByItsReasonOnly`,
    `${channels}TestAC20RetriesWaitAsSlackSaysAndDouble`,
    `${channels}TestAC20AStoppedClockEndsTheRetries`,
    `${channels}TestAC20SendShowsNotesInOrderAwayFromTheCallerAndNothingAfterClose`,
    `${slack}TestAC20TheClientNamesEachFailureByItsReasonOnly`,
    `${slack}TestAC20AnUnreachableSlackIsATransientFailure`,
  ),
)
void test(
  'AC-21: a high risk card has no buttons and a forged answer is refused',
  goProof(`${server}TestAC21AHighRiskCardHasNoButtonsAndAForgedAnswerIsRefused`),
)
void test(
  'AC-22: a high risk approval refuses every verified answer',
  goProof(
    `${engine}TestAC22AHighRiskApprovalRefusesEveryVerifiedAnswer`,
    `${channels}TestAC22ARefusedAnswerAndAModalOnAnUnknownApproval`,
  ),
)
void test(
  'AC-23: a mapping removed after the card posted is unmapped',
  goProof(
    `${server}TestAC23AMappingRemovedAfterTheCardPostedIsUnmapped`,
    `${approvers}TestAC23ARemovedEntryStopsMappingAtOnce`,
  ),
)
void test(
  'AC-24: a refused press records nothing and replies only to the presser',
  goProof(refusedPress),
)
void test('AC-25: the starter is refused in the style of ineligible', goProof(starter))
void test(
  'AC-26: a second answer of the same person is a repeat',
  goProof(secondPress, `${channels}TestAC26ASecondAnswerOfTheSamePersonIsARepeat`),
)
void test(
  'AC-27: no card shows a stale button',
  goProof(materialEdit, deadline, `${slack}TestCardStatesShowNoStaleButton`),
)
void test(
  'AC-28: an unanswered high risk card expires',
  goProof(
    `${server}TestAC28AnUnansweredHighRiskCardExpires`,
    `${channels}TestAC28AFailedUpdateOrReplyIsReportedNotFatal`,
  ),
)
void test(
  'AC-29: a console answer updates the card and a Slack press counts once',
  goProof(
    `${server}TestAC29AConsoleAnswerUpdatesTheCardAndASlackPressCountsOnce`,
    `${slack}TestAC29TheFakeRecordsEveryCallItReceives`,
  ),
)
void test(
  'AC-30: an answered card gets no more nudges',
  goProof(`${server}TestAC30AnAnsweredCardGetsNoMoreNudges`),
)
void test('AC-31: nudges post once in the thread', goProof(nudges))
void test(
  'AC-32: a modal closed without submit leaves the card open',
  goProof(
    `${server}TestAC32AModalClosedWithoutSubmitLeavesTheCardOpen`,
    `${channels}TestAC32TheModalOpensFromAPressOnAnOpenCard`,
  ),
)
void test('AC-33: a repeated press changes nothing', goProof(secondPress))
void test(
  'AC-34: an expired trigger leaves the card answerable once',
  goProof(
    `${server}TestAC34AnExpiredTriggerLeavesTheCardAnswerableOnce`,
    `${slack}TestAC34TheFakeFailsAsSet`,
  ),
)
void test(
  'AC-35: every driver passes the conformance assertions',
  goProof(
    `${conformance}TestAC35TheConformanceAssertionsRunOnAnyDriver`,
    `${conformance}TestAC35ADriverThatBreaksTheContractIsNamed`,
    `${slack}TestAC35TheFakePassesTheDriverConformance`,
    `${slack}TestAC35TheLiveClientPassesTheDriverConformanceOverHTTPTest`,
    `${guard}TestAC35TheGuardHoldsAChannelForEachSignedSlackConnection`,
  ),
)
void test(
  'AC-36: a press played on fakes goes through the same entry',
  goProof(
    `${server}TestAC36APressPlayedOnFakesGoesThroughTheSameEntry`,
    `${server}TestAC36APressOnFakesNeedsTheDevKeyOrOperator`,
    `${channels}TestAC36AFixtureIsSignedOnFakesOnly`,
    `${channels}TestAC36ALiveDeskReadsTheEnvSecretAndPlaysNoFixture`,
  ),
)
void test(
  'AC-38: the card shows only what a person needs',
  goProof(
    `${channels}TestAC38TheCardShowsOnlyWhatAPersonMayChange`,
    `${slack}TestACardShowsWhatAPersonNeedsAndNoMore`,
    `${guard}TestAC38TheRunPageLinkReachesTheConsoleWhateverTheListenAddress`,
  ),
)
void test(
  'AC-39: a console answer stays an unverified name',
  goProof(`${server}TestAC39AConsoleAnswerStaysAnUnverifiedName`),
)
void test(
  'AC-40: a flood of refused presses is bounded',
  goProof(
    `${server}TestAC40AFloodOfRefusedPressesIsRecordedAndOnlyThreeAnswered`,
    `${channels}TestAC40RepliesAreBoundedPerPersonAndAFailedOneIsLogged`,
    refusedPress,
  ),
)
void test(
  'AC-41: only an exact user id maps',
  goProof(`${approvers}TestLookupMapsOnlyAnExactUserID`, refusedPress),
)
