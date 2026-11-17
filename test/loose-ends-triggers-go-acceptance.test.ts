import { test } from 'node:test'

import { goProof, optInProof } from './go-proofs/runner.js'

const door = (name: string): string => `internal/door/${name}`
const server = (name: string): string => `internal/server/${name}`
const guard = (name: string): string => `cmd/guard/${name}`

void test(
  'AC-9, TD-01M7MF8XB2Q32FNS3SQ4YCRYE0: forged-hint-consumes-no-repeat-record, and the genuine notice starts its run',
  goProof(
    server('TestTD01M7MF8XB2AC9ForgedHintConsumesNoRepeatRecord'),
    door('TestTD01M7MF8XB2AC9AHintNoticeIsKeyedOnTheFetchedStateOfItsItem'),
    guard('TestTD01M7MF8XB2AC9TheGuardReadsAHintItemOnlyWithTheRouteCompiledReadTool'),
  ),
)

void test(
  'AC-10: a hint whose fetch fails keeps no repeat record and answers the vendor a retryable 503',
  goProof(
    server('TestTD01M7MF8XB2AC10AHintWhoseFetchFailsKeepsNothingAndIsRetryable'),
    door('TestTD01M7MF8XB2AC10AFailedFetchAnswersARetryable503NamingNoKey'),
  ),
)

void test(
  'AC-11: unverified hint notices over the connection rate are refused before any fetch',
  goProof(
    server('TestTD01M7MF8XB2AC11ABurstOfHintNoticesOverTheConnectionRateIsRefusedBeforeAnyFetch'),
    door('TestTD01M7MF8XB2AC11UnverifiedNoticesOverTheConnectionLimitAreRefusedBeforeAnyRead'),
  ),
)

void test(
  'AC-12: concurrent deliveries with one repeat key start one run',
  goProof(server('TestTD01M7MF8XB2AC12ConcurrentDeliveriesWithOneRepeatKeyStartOneRun')),
)

void test(
  'AC-13: a resend after the key format change starts one run under the new key',
  goProof(server('TestTD01M7MF8XB2AC13AResendAfterTheKeyFormatChangeStartsOneRunUnderTheNewKey')),
)

void test(
  'AC-14: repeat records past their window are purged by the indexed expiry',
  goProof(
    'internal/store/sqlstore/TestAC14RepeatRecordsPastTheirWindowArePurgedByTheIndexedExpiry',
  ),
)

void test(
  'AC-15, TD-01M7MG1TA2F8R40Y6B7PQRMAAH: two same-second WooCommerce orders start two runs',
  goProof(
    server('TestTD01M7MG1TA2AC15WoocommerceSameSecondOrdersStartTwoRuns'),
    door('TestTD01M7MG1TA2AC15TwoOrdersInOneSecondSharingADeliveryIDAreTwoKeys'),
  ),
)

void test(
  'AC-16: a WooCommerce topic without date_modified_gmt falls back, and two edits in one second collapse',
  goProof(
    door('TestTD01M7MG1TA2AC16ATopicWithoutDateModifiedFallsBackAndTwoEditsInOneSecondCollapse'),
  ),
)

void test(
  'AC-17, TD-01M7CQJ7W62WSZNTAZP6HXZ1CK: a crashed pending claim is taken over after its lease',
  goProof(door('TestTD01M7CQJ7W62AC17CrashedPendingClaimTakenOverAfterLease')),
)

const takenOver =
  '27_TD-01M7CQJ7W62_AC-17_AC-12_a_claim_taken_over_is_neither_settled_nor_let_go_by_its_old_holder'

void test(
  'AC-17, TD-01M7CQJ7W62WSZNTAZP6HXZ1CK: a start slower than the lease never overwrites the claim that took it over',
  goProof(
    door('TestTD01M7CQJ7W62AC17AStartSlowerThanTheLeaseNeverOverwritesTheClaimThatTookItOver'),
    `internal/store/memory/TestStoreConformanceOnTheMemoryStore/${takenOver}`,
    `internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore/${takenOver}`,
  ),
)

void test(
  'AC-12: a failed start slower than the lease never lets go the claim that took it over, so no third run starts',
  goProof(
    door('TestTD01M7CQJ7W62AC12AFailedStartSlowerThanTheLeaseNeverLetsGoTheClaimThatTookItOver'),
  ),
)

void test(
  'AC-17: on Postgres, a claim taken over is neither settled nor let go by its old holder (opt-in)',
  optInProof(`internal/store/postgres/TestAC1AC22StoreConformanceOnPostgres/${takenOver}`),
)
