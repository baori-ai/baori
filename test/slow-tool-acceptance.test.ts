import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const guard = 'cmd/guard/'
const engine = 'internal/engine/'
const slow = 'internal/engine/slowtool/'
const lease = 'internal/engine/runlock/'
const tickets = 'internal/tickets/'
const store = 'internal/store/'

void test(
  'AC-114: a run parked by one guard process is finished from its ticket by a fresh one on the same file',
  goProof(`${guard}TestAC114ARunParkedOnASlowToolIsFinishedByAFreshGuardProcessFromItsTicket`),
)

void test(
  'AC-115: a slow tool step carries slow and its deadline, one hour when none is named',
  goProof(
    'internal/plan/TestAC115APlanReadsASlowToolAndItsDeadline',
    `${slow}TestAC115AStepWithNoDeadlineGetsTheOneHourDefault`,
  ),
)

void test(
  'AC-116: a slow tool that returns nothing parks its run with the marker, and a value ends it',
  goProof(
    'internal/worker/wire/TestAC116ASlowCallCarriesItsTicketAndAParkedAnswerReadsBack',
    `${slow}TestAC116AQuickCallCarriesNoTicketAndAValueIsNotParked`,
    `${engine}TestAC116ASlowToolThatReturnsNothingParksTheRunWithAMarkerAndNoAddress`,
    `${engine}TestAC116ASlowToolThatReturnsAValueEndsWithoutParking`,
  ),
)

void test(
  'AC-117: a ticket opens only as minted, answers each refusal, reaches the engine with no key and never logs its token',
  goProof(
    `${tickets}TestAC117AMintedTicketOpensOnTheFrontDoorUntilItsDeadline`,
    `${tickets}TestAC117ABadOrAlteredTokenOrAnotherKeyOpensNothing`,
    `${tickets}TestAC117TheTicketRouteAnswersEachRefusalAndNeverLogsTheToken`,
    'internal/memory/TestAC117TheTicketKeyHasItsOwnLabelAndNeverEqualsAnotherKey',
    'internal/server/TestAC117ATicketAnswerReachesTheEngineWithNoKeyIsRateLimitedAndNeverLogsTheToken',
    `${engine}TestAC117ATicketForNoSlowStepOrAnEndedRunOrNoRunAnswersNothing`,
  ),
)

void test(
  'AC-118: the first accepted answer is the untrusted output, a second changes nothing, an early one is held',
  goProof(
    `${engine}TestAC118TheFirstAnswerTheSchemaAcceptsBecomesTheUntrustedOutputAndASecondChangesNothing`,
    `${engine}TestAC118ASecondAnswerToAWaitingRunIsAlreadyReceived`,
    `${engine}TestAC118AnAnswerPostedBeforeTheParkIsHeldAndAppliedOnceAfterIt`,
    `${engine}TestAC118AHeldAnswerIsAppliedByAFreshEngineAndASlowWriteIsNeverSentAgain`,
    `${slow}TestAC118AnAnswerIsKeptDeliveredAndGivenAgainOnResume`,
  ),
)

void test(
  'AC-119: two guards never drive one run, and a lapsed run is resumed at the next start',
  goProof(
    `${lease}TestAC119TwoGuardsNeverDriveOneRunWhileItsLeaseIsLive`,
    `${lease}TestAC119ALapsedLeaseOfADeadGuardIsTakenOverAndTheOldHolderStopsWriting`,
    `${engine}TestAC119ARunFoundRunningWithNoDriveIsResumedFromItsRecord`,
    `${guard}TestAC119ARunFoundRunningAtStartIsResumedFromItsRecordNotInterrupted`,
    `${guard}TestAC119ARunsListThatCannotBeReadOrATicketKeyThatCannotStopsTheStart`,
  ),
)

void test(
  'AC-120: two guards on one store never sync one set at once',
  goProof('internal/knowledge/syncs/TestAC120TwoGuardsOnOneStoreNeverSyncOneSetAtOnce'),
)

void test(
  'AC-121: the memory and embedded stores keep leases and first ticket answers at schema version 9',
  goProof(
    `${store}memory/TestAC121ClaimsConformanceOnTheMemoryStore`,
    `${store}embedded/TestAC121ClaimsConformanceOnTheEmbeddedStore`,
    `${store}embedded/TestAC121AVersion8StoreWithRunsMigratesTo10IntactAndADownWithAnswersIsRefused`,
    `${store}sqlstore/claimtable/TestAC121ALeaseIsTakenOnceRenewedByItsHolderAndTakenOverOnceLapsed`,
    `${store}sqlstore/claimtable/TestAC121AFirstTicketAnswerIsKept`,
    `${store}conformance/claims/TestAC121ClaimsConformanceRunsOnOneHandle`,
  ),
)

void test(
  'AC-18: acceptance test 2 on the front desk path and early events: an early ticket answer is never lost',
  goProof(
    `${engine}TestAC118AHeldAnswerIsAppliedByAFreshEngineAndASlowWriteIsNeverSentAgain`,
    `${engine}TestAC22AnEventAddressedToARunBeforeItsStepParksIsTakenOnceWhenItParks`,
    `${tickets}TestAC16ManySendersOfOneAnswerApplyItOnce`,
    `${tickets}TestFR19ALostTicketCheckCostsOneReadAndNeverASecondApply`,
    `${store}memory/TestAC121ClaimsConformanceOnTheMemoryStore`,
    `${store}embedded/TestAC121ClaimsConformanceOnTheEmbeddedStore`,
  ),
)
