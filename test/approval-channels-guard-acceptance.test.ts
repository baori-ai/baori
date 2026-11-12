import { goProofs } from './go-proofs/runner.js'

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

goProofs({
  'AC-2': [
    `${server}TestAC2ACardPostsAndASignedApproveResumesTheRun`,
    `${engine}TestAC2TheEngineTellsTheChannelsAndWritesWhatTheyDid`,
  ],
  'AC-3': [
    `${server}TestAC3TheChangeModalApprovesADifferentAmount`,
    `${channels}TestAC3AChangedValueShowsBothAndAnEqualOneDoesNot`,
  ],
  'AC-4': [refusedPress, `${approvers}TestLookupMapsOnlyAnExactUserID`],
  'AC-5': [
    refusedPress,
    `${approvers}TestSlotJudgesAVerifiedIdentity`,
    `${engine}TestAC9AVerifiedAnswerTakesTheSameStorePath`,
  ],
  'AC-6': [starter],
  'AC-7': [`${server}TestAC7OneIdentityInSlackAndTheConsoleCountsOnce`],
  'AC-8': [secondPress],
  'AC-9': [deadline, `${engine}TestAC9AVerifiedAnswerTakesTheSameStorePath`],
  'AC-10': [
    materialEdit,
    `${channels}TestAC10ACardLivesThroughProgressReplacementNudgesAndExpiry`,
    `${slack}TestAC10ACardOfTwoApprovalsShowsItsProgress`,
  ],
  'AC-11': [nudges],
  'AC-12': [`${server}TestAC12NoTokenOrSecretInEventsCardsOrLogs`],
  'AC-14': [`${channels}TestAC14TheAcknowledgementComesBeforeTheEngineAnswers`],
  'AC-15': [
    `${server}TestAC15APressThatDoesNotVerifyReachesNothing`,
    `${server}TestAC15AnAnswersRouteNeedsAChannelAndAPressNeedsFakes`,
    `${slack}TestAC15AFixturePressIsSignedAsSlackSignsIt`,
  ],
  'AC-16': [deadline],
  'AC-17': [`${server}TestAC17TheConsoleMeetsTheSameDeadline`],
  'AC-18': [`${server}TestAC18TwoAnswersAtOnceRecordExactlyOne`],
  'AC-19': [
    `${server}TestAC19AChangeOutsideWhatMayChangeIsRefusedServerSide`,
    `${channels}TestAC19ASubmitIsReadAsTheTypeItChanges`,
    `${channels}TestAC19EachFieldOfAChangeIsJudgedAlone`,
    `${slack}TestAC19ASubmissionCarriesEveryFieldItHolds`,
  ],
  'AC-20': [
    `${server}TestAC20AFailedPostRetriesOrStopsAndTheConsoleStillAnswers`,
    `${server}TestAC20AStalledPostNeverHoldsAConsoleAnswerAndShutdownStopsIt`,
    `${channels}TestAC20AFailureIsNamedByItsReasonOnly`,
    `${channels}TestAC20RetriesWaitAsSlackSaysAndDouble`,
    `${channels}TestAC20AStoppedClockEndsTheRetries`,
    `${channels}TestAC20SendShowsNotesInOrderAwayFromTheCallerAndNothingAfterClose`,
    `${slack}TestAC20TheClientNamesEachFailureByItsReasonOnly`,
    `${slack}TestAC20AnUnreachableSlackIsATransientFailure`,
  ],
  'AC-21': [`${server}TestAC21AHighRiskCardHasNoButtonsAndAForgedAnswerIsRefused`],
  'AC-22': [
    `${engine}TestAC22AHighRiskApprovalRefusesEveryVerifiedAnswer`,
    `${channels}TestAC22ARefusedAnswerAndAModalOnAnUnknownApproval`,
  ],
  'AC-23': [
    `${server}TestAC23AMappingRemovedAfterTheCardPostedIsUnmapped`,
    `${approvers}TestAC23ARemovedEntryStopsMappingAtOnce`,
  ],
  'AC-24': [refusedPress],
  'AC-25': [starter],
  'AC-26': [secondPress, `${channels}TestAC26ASecondAnswerOfTheSamePersonIsARepeat`],
  'AC-27': [materialEdit, deadline, `${slack}TestCardStatesShowNoStaleButton`],
  'AC-28': [
    `${server}TestAC28AnUnansweredHighRiskCardExpires`,
    `${channels}TestAC28AFailedUpdateOrReplyIsReportedNotFatal`,
  ],
  'AC-29': [
    `${server}TestAC29AConsoleAnswerUpdatesTheCardAndASlackPressCountsOnce`,
    `${slack}TestAC29TheFakeRecordsEveryCallItReceives`,
  ],
  'AC-30': [`${server}TestAC30AnAnsweredCardGetsNoMoreNudges`],
  'AC-31': [nudges],
  'AC-32': [
    `${server}TestAC32AModalClosedWithoutSubmitLeavesTheCardOpen`,
    `${channels}TestAC32TheModalOpensFromAPressOnAnOpenCard`,
  ],
  'AC-33': [secondPress],
  'AC-34': [
    `${server}TestAC34AnExpiredTriggerLeavesTheCardAnswerableOnce`,
    `${slack}TestAC34TheFakeFailsAsSet`,
  ],
  'AC-35': [
    `${conformance}TestAC35TheConformanceAssertionsRunOnAnyDriver`,
    `${conformance}TestAC35ADriverThatBreaksTheContractIsNamed`,
    `${slack}TestAC35TheFakePassesTheDriverConformance`,
    `${slack}TestAC35TheLiveClientPassesTheDriverConformanceOverHTTPTest`,
    `${guard}TestAC35TheGuardHoldsAChannelForEachSignedSlackConnection`,
  ],
  'AC-36': [
    `${server}TestAC36APressPlayedOnFakesGoesThroughTheSameEntry`,
    `${server}TestAC36APressOnFakesNeedsTheDevKeyOrOperator`,
    `${channels}TestAC36AFixtureIsSignedOnFakesOnly`,
    `${channels}TestAC36ALiveDeskReadsTheEnvSecretAndPlaysNoFixture`,
  ],
  'AC-38': [
    `${channels}TestAC38TheCardShowsOnlyWhatAPersonMayChange`,
    `${slack}TestACardShowsWhatAPersonNeedsAndNoMore`,
    `${guard}TestAC38TheRunPageLinkReachesTheConsoleWhateverTheListenAddress`,
  ],
  'AC-39': [`${server}TestAC39AConsoleAnswerStaysAnUnverifiedName`],
  'AC-40': [
    `${server}TestAC40AFloodOfRefusedPressesIsRecordedAndOnlyThreeAnswered`,
    `${channels}TestAC40RepliesAreBoundedPerPersonAndAFailedOneIsLogged`,
    refusedPress,
  ],
  'AC-41': [`${approvers}TestLookupMapsOnlyAnExactUserID`, refusedPress],
})
