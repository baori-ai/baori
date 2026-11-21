import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProofsBy } from './go-proofs/proof-tests.js'
import { goProof } from './go-proofs/runner.js'
import { debts } from './tech-debt/overview.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const engine = 'internal/engine/'
const wakes = 'internal/wakes/'
const driver = 'internal/wakes/eventbridge/'
const guard = 'cmd/guard/'
const pinned = goProof(
  `${driver}TestAC88TheDriverIsProvenOnTheEmulatorAndItsUnitTestsStayInProcess`,
)

const proved = goProofsBy({
  'AC-29': [
    `${guard}TestAC29WithNoProcessBetweenWakesAReminderArmsTheNextAndTheNextResumesTheRun`,
    `${driver}TestAC87OnceRepeatAndCancelAreSignedRequestsOfTheRightShape`,
  ],
  'AC-83': [
    `${guard}TestAC83WithServeStoppedGuardWakeSendsTheReminderAndEscalationAndExpiresTheApproval`,
    `${engine}TestAC83AnApprovalArmsItsReminderEscalationAndDeadlineAndEachFiresThroughItsWake`,
    `${engine}TestAC83ARunParkedAtItsBudgetArmsItsStopAndTheWakeStopsIt`,
  ],
  'AC-84': [
    `${guard}TestAC84ServeArmsTheScheduleAndGuardWakeStartsItOnceRecordsAnOverlapAndCancelsAWakeOfARemovedRoute`,
    `${wakes}TestAC84AC85ARepeatedDeliveryIsADuplicateAndARouteStillGoingIsAnOverlap`,
    `${wakes}TestAC84ARemovedRouteCancelsItsOwnWakeAndOnlyARouteWakeIsCancelled`,
    `${wakes}TestAC84AC102AnUnreadableTableOrARouteThisGuardCannotFireFailsTheWakeAndCancelsNothing`,
    `${guard}TestAC84AnUnreadableEntriesFileFailsGuardWakeAndCancelsNothing`,
  ],
  'AC-85': [
    `${guard}TestAC85AScheduledSyncFiresThroughGuardWakeOnceForARepeatedDelivery`,
    `${wakes}TestAC84AC85ARepeatedDeliveryIsADuplicateAndARouteStillGoingIsAnOverlap`,
  ],
  'AC-86': `${guard}TestAC86TheInsideDefaultArmsNothingAndItsLoopExpiresTheApproval`,
  'AC-87': [
    `${driver}TestAC87OnceRepeatAndCancelAreSignedRequestsOfTheRightShape`,
    `${wakes}TestAC101EveryRouteGetsItsOwnNameAndEachFits64Characters`,
  ],
  'AC-89': [
    `${engine}TestAC89AnApproverSeesTheApprovalExpiredWithinAMinuteOfItsDeadline`,
    `${guard}TestAC89TheApproverSeesTheApprovalExpiredAtItsArmedDeadline`,
  ],
  'AC-90': [
    "internal/store/memory/TestStoreConformanceOnTheMemoryStore/28_B9a_AC-90_of_two_guards_claiming_one_wake's_route_and_time_exactly_one_claims_it",
    "internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore/28_B9a_AC-90_of_two_guards_claiming_one_wake's_route_and_time_exactly_one_claims_it",
  ],
  'AC-91': [
    `${engine}TestAC91AnApprovalWhoseWakesCannotBeArmedIsKeptLoggedAndExpiredByTheDailySweep`,
    `${wakes}TestAC91ArmingTriesThreeTimesWithABoundedBackoffThenLogsTheWakeNotArmed`,
  ],
  'AC-92': [
    `${wakes}TestAC92AWakePayloadIsReadOnlyWhenItIsAWellFormedWake`,
    `${guard}TestAC92AMalformedWakeExitsNonZeroAndOpensNothing`,
  ],
  'AC-93': `${driver}TestAC93AOneTimeWakeUnderAMinuteAheadIsArmedAMinuteFromNow`,
  'AC-94': `${driver}TestAC94EachCadenceIsTheCronAndZoneThatFireAsSchedulerNextDoes`,
  'AC-95': [
    `${driver}TestAC95ACadenceChangedOnReloadIsCreatedThenUpdatedWithEveryFieldAndKeptOnce`,
    'internal/entries/TestAC95TheWatcherHearsEveryTableSetSwapsIn',
  ],
  'AC-96': `${engine}TestAC96AReminderWakeAfterTheAnswerSendsNoReminder`,
  'AC-97': `${engine}TestAC97EscalationAndDeadlineWakesAfterTheAnswerChangeNothing`,
  'AC-98': `${engine}TestAC98AReminderAndAnEscalationDeliveredTwiceAreEachSentOnce`,
  'AC-99': `${engine}TestAC99AParkWakeLeavesARunWhoseBudgetWasRaisedAlone`,
  'AC-100': `${engine}TestAC100ADailySweepDeliveredTwiceChangesNothingTheSecondTime`,
  'AC-101': [
    `${wakes}TestAC101EveryRouteGetsItsOwnNameAndEachFits64Characters`,
    `${wakes}TestAC101ApprovalAndParkWakeNamesFitAndStayApart`,
  ],
  'AC-102': [
    `${wakes}TestAC102AnHourlyWakeHalfAnHourLateStartsAndOneAnHourAndAHalfLateIsMissed`,
    `${wakes}TestAC84AC102AnUnreadableTableOrARouteThisGuardCannotFireFailsTheWakeAndCancelsNothing`,
  ],
  'AC-103': [
    `${wakes}TestAC103AWakeOffItsCadenceOrTooFarAheadIsRefusedAndClaimsNothing`,
    `${guard}TestAC103AC110ARefusedWakeExitsNonZeroStartsNothingAndLogsItsOutcome`,
  ],
  'AC-104': [
    `${driver}TestAC104TheEndpointIsHttpsOrPlainHttpOnThisMachineOnly`,
    `${guard}TestAC104TheEndpointIsRefusedOnPlainHttpBeyondThisMachine`,
  ],
  'AC-105': [
    `${guard}TestAC105EachMissingSettingIsNamedAndServeAndGuardWakeArmNothing`,
    `${guard}TestAC105EventBridgeWakesAreRefusedOnTheMemoryAndEmbeddedStores`,
  ],
  'AC-106': `${guard}TestAC106ServeStopsWhenTheDailySweepIsNotArmedAndKeepsServingWhenAReloadArmFails`,
  'AC-107': `${driver}TestAC107NoErrorTextHoldsTheSecretTheTokenOrTheAuthorization`,
  'AC-108': [
    `${driver}TestAC108AThrottleIsRetriedAServerErrorGivesUpAfterThreeAndARefusalFailsAtOnce`,
    `${driver}TestAC108TheBackoffStartsAt200MillisecondsAndAClosedEndpointIsRetriedThenNamed`,
  ],
  'AC-109':
    'internal/sigv4/TestAC109ASchedulerRequestCarriesNoChecksumAndVerifiesWhileS3SignsAsBefore',
  'AC-110': [
    `${wakes}TestAC110EveryWakeLogsOneLineWithItsKindNameRouteTimeAndOutcome`,
    `${guard}TestAC103AC110ARefusedWakeExitsNonZeroStartsNothingAndLogsItsOutcome`,
    `${guard}TestAC84ServeArmsTheScheduleAndGuardWakeStartsItOnceRecordsAnOverlapAndCancelsAWakeOfARemovedRoute`,
  ],
  'AC-111': `${engine}TestAC111AnAnswerAfterTheDeadlineIsRefusedBeforeTheDeadlineWakeRuns`,
  'AC-112': `${driver}TestAC112EveryScheduleCarriesTheRetryPolicyTheTargetAndNoDeadLetterQueue`,
})

void test(
  'AC-29: with no process between wakes, a reminder arms the next, the next resumes the run, and each wake deletes itself',
  proved('AC-29'),
)
void test(
  'AC-83: with serve stopped, the armed reminder, escalation, deadline and park stop fire through guard wake',
  proved('AC-83'),
)
void test(
  'AC-84: an agent schedule fires once per time, records an overlap and cancels the wake of a removed route',
  proved('AC-84'),
)
void test(
  'AC-85: a scheduled knowledge sync fires through guard wake once and records an overlap',
  proved('AC-85'),
)
void test('AC-86: the inside default arms nothing and keeps its loops', proved('AC-86'))
void test(
  'AC-87: the driver sends signed create, update and delete requests of the right shape',
  proved('AC-87'),
)

void test('AC-88: RL-0671 is closed by the emulator proof and the driver unit tests stay in process', async () => {
  const entry = debts().find((debt) => debt.title.startsWith('RL-0671: the B9a wakes'))
  assert.equal(entry?.status, 'closed')
  const overview = readFileSync(join(root, 'docs/instructions/tech-debt/overview.md'), 'utf8')
  assert.doesNotMatch(overview, /RL-0671: the B9a wakes/)
  await pinned()
})

void test(
  'AC-89: the approver sees the approval expired within a minute of its deadline',
  proved('AC-89'),
)
void test('AC-90: two guard wakes for one route and time start one run', proved('AC-90'))

void test('AC-90: the Postgres store job races two guard wake processes on one store', () => {
  const suite = readFileSync(join(root, 'runtime/cmd/guard/wake_race_test.go'), 'utf8')
  assert.match(suite, /func TestAC90TwoGuardWakesForOneRouteAndTimeStartOneRun/)
  assert.match(suite, /conformance\.PostgresURL/)
})

void test(
  'AC-91: an approval whose wakes cannot be armed is kept, logged and expired by the daily sweep',
  proved('AC-91'),
)
void test('AC-92: a malformed wake exits non-zero and starts and claims nothing', proved('AC-92'))
void test('AC-93: a one-time wake under a minute ahead is armed a minute from now', proved('AC-93'))
void test(
  'AC-94: each cadence is the cron and zone that fire as scheduler.Next does',
  proved('AC-94'),
)
void test(
  'AC-95: a cadence changed on reload is updated with every field and kept once',
  proved('AC-95'),
)
void test('AC-96: a reminder wake after the answer sends no reminder', proved('AC-96'))
void test('AC-97: escalation and deadline wakes after the answer change nothing', proved('AC-97'))
void test('AC-98: a reminder and an escalation delivered twice are each sent once', proved('AC-98'))
void test('AC-99: a park wake leaves a run whose budget was raised alone', proved('AC-99'))
void test('AC-100: a daily sweep delivered twice changes nothing the second time', proved('AC-100'))
void test('AC-101: every wake gets its own name within 64 characters', proved('AC-101'))
void test(
  'AC-102: an hourly wake half an hour late starts and one an hour and a half late is missed',
  proved('AC-102'),
)
void test(
  'AC-103: a wake off its cadence or too far ahead is refused and claims nothing',
  proved('AC-103'),
)
void test('AC-104: the endpoint is https or plain http on this machine only', proved('AC-104'))
void test('AC-105: each missing setting is named and nothing is armed', proved('AC-105'))
void test(
  'AC-106: serve stops when the daily sweep is not armed and keeps serving when a reload arm fails',
  proved('AC-106'),
)
void test(
  'AC-107: no error text holds the secret, the token or the Authorization header',
  proved('AC-107'),
)
void test(
  'AC-108: a throttle is retried, a server error gives up after three and a refusal fails at once',
  proved('AC-108'),
)
void test(
  'AC-109: a scheduler request carries no checksum and S3 signs as before',
  proved('AC-109'),
)
void test('AC-110: every wake logs one line with its outcome and exits by it', proved('AC-110'))
void test(
  'AC-111: an answer after the deadline is refused before the deadline wake runs',
  proved('AC-111'),
)
void test(
  'AC-112: every schedule carries the retry policy, the target and no dead-letter queue',
  proved('AC-112'),
)

void test('AC-113: the guard command docs give guard wake, its settings, the setup, the policy and the way back', () => {
  const doc = readFileSync(
    join(root, 'docs/modules/guard/features/guard-command/technical.md'),
    'utf8',
  )
  for (const named of [
    '`guard wake`',
    '`--wakes`',
    'AWS_REGION',
    'AWS_ACCESS_KEY_ID',
    'AWS_SECRET_ACCESS_KEY',
    'AWS_SESSION_TOKEN',
    'BAORI_WAKES_GROUP',
    'BAORI_WAKES_TARGET_ARN',
    'BAORI_WAKES_ROLE_ARN',
    'BAORI_DRIVERS_AWS_ENDPOINT',
    '### Setting up AWS by hand',
    'create-schedule-group',
    'scheduler:CreateSchedule',
    'scheduler:UpdateSchedule',
    'scheduler:DeleteSchedule',
    'iam:PassRole',
    '### Switching back to inside',
  ]) {
    assert.ok(doc.includes(named), `technical.md does not name ${named}`)
  }
  const back = doc.slice(doc.indexOf('### Switching back to inside'))
  assert.ok(
    back.indexOf('Delete the schedule group') < back.indexOf('Restart serve with `--wakes inside`'),
  )
})
