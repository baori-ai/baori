/**
 * Which Go tests prove which acceptance criterion of the entries change, as package/TestName. paqad's ac-test-mapping
 * gate reads titles in .test.ts files and never scans _test.go, so entries-guard-acceptance.test.ts runs these by name.
 */
const server = 'internal/server/'
const door = 'internal/door/'
const keys = 'internal/keys/'
const entries = 'internal/entries/'
const scheduler = 'internal/scheduler/'

export const entriesProofs: Record<string, string[]> = {
  'AC-8': [`${server}TestAC8AScheduledRunRecordsTheScheduleAsActorAndEntry`],
  'AC-17': [`${scheduler}TestAC17BothDaylightSavingNightsFireOnce`],
  'AC-18': [`${scheduler}TestAC18MonthlyOnLastDayFiresOnTheTrueLastDayOnly`],
  'AC-19': [
    `${door}TestAC19AWrongAndAnExpiredKeyGetTheSameRefusalAndAnInsufficientOneA403`,
    `${server}TestAC19AWrongKeyAndAnInsufficientKeyAreRefusedWithoutSayingWhy`,
    `${server}TestAC19MCPRefusesAWrongKeyWithTheHTTPSentenceAndChecksTheCall`,
  ],
  'AC-20': [`${keys}TestAC20AKeyExpiringAtTPassesAtTMinusOneSecondAndNotAtT`],
  'AC-23': [`${door}TestAC23OnlyLoopbackOnAPublicRouteStartsWithNoKey`],
  'AC-24': [`${door}TestAC24TheSixtyFirstCallInAWindowWaitsAndTheNextWindowPasses`],
  'AC-25': [`${door}TestAC25AParallelBurstAdmitsExactlyTheLimit`],
  'AC-26': [
    `${entries}TestAC26AMissingOrInvalidFileIsRefusedAndTheSourceRoutesNothing`,
    `${server}TestAC26AnInvalidEntriesFileRefusesTheReloadAndKeepsThePreviousRoutes`,
  ],
  'AC-27': [`${scheduler}TestAC27ARemovedScheduleNoLongerFires`],
  'AC-31': [`${server}TestAC31AShippedGuardHasNoClockRoute`],
  'AC-32': [`${keys}TestAC32ARevokedKeyIsRefusedOnTheNextLookup`],
  'AC-33': [`${door}TestAC33TheDevKeyIsRefusedLiveAndRunsAsDevOnFakes`],
  'AC-34': [`${server}TestAC34ANamedKeySeesOnlyItsAgentsRunsAndCannotReload`],
  'AC-35': [
    `${server}TestAC35ASkippedTimeShowsInTheRunListWithItsReason`,
    `${scheduler}TestFR64AMissedTimeIsSkippedAndAnOverlapIsSkippedWithItsReason`,
  ],
  'AC-36': [`${server}TestAC36AScheduledOnlyAgentCannotBeStartedOnDemandByAnyKey`],
  'AC-40': [`${server}TestAC40AnOperatorKeyOnALiveGuardReloadsReadsAndStarts`],
}
