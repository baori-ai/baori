// @obligation AC-18
// @obligation AC-19
// @obligation AC-20
// @obligation AC-21
// @obligation AC-35
// @obligation AC-36
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const feed = (name: string): string => `internal/egret/auditfeed/${name}`
const settings = (name: string): string => `internal/egret/egretsettings/${name}`
const egret = (name: string): string => `internal/egret/${name}`
const connector = (name: string): string => `cmd/connector/${name}`

void test(
  "AC-18: the hash recipe is Egret's golden vector and the published sample chains under it",
  goProof(feed('TestAC18TheHashRecipeIsEgretsGoldenVector')),
)

void test(
  'AC-18: the settings database stores a batch whole under the company lock',
  goProof(settings('TestAC18OnPostgresABatchIsStoredWholeUnderTheCompanyLock')),
)

void test(
  'AC-18: a valid batch is stored whole and confirmed until a later one moves past it',
  goProof(feed('TestAC18AValidBatchIsStoredWholeAndConfirmedUntilALaterOneMovesPast')),
)

void test(
  'AC-18: the signed confirmation survives a restart',
  goProof(feed('TestAC18TheConfirmationSurvivesARestart')),
)

void test(
  'AC-18: a delivered sync hands the batch to the sink, signed with the server key',
  goProof(
    egret('TestAC18ADeliveredSyncHandsTheAuditBatchToTheSinkSignedWithTheServerKey'),
    egret('TestAC18AConnectorWithNoServerKeySignsNothing'),
  ),
)

void test(
  'AC-19: a repeated batch stores nothing and re-sends the same confirmation',
  goProof(feed('TestAC19ARepeatedBatchStoresNothingAndResendsTheSameConfirmation')),
)

void test(
  'AC-19: each failure of the settings database stores nothing',
  goProof(settings('TestAC19OnPostgresEachFailureStoresNothing')),
)

void test(
  'AC-19: each mismatch is refused with its code and stores nothing',
  goProof(
    feed('TestAC19EachMismatchIsRefusedWithItsCodeAndStoresNothing'),
    feed('TestAC19WhatCannotBeTakenChangesNothing'),
  ),
)

void test(
  'AC-19: a refused batch is reported and the connector keeps syncing',
  goProof(egret('TestAC19ARefusedBatchIsReportedAndTheConnectorKeepsSyncing')),
)

void test(
  'AC-20: the report carries asleep_at and settings_schema_version, left out when unset',
  goProof(
    egret('TestAC20TheReportCarriesTheSleepNoticeAndTheSettingsVersion'),
    feed('TestAC20TheSleepNoticeIsReportedUntilCleared'),
    feed('TestAC20AnAsleepAnswerSetsTheSleepNoticeUntilAnAnswerThatIsNot'),
    feed('TestAC20TheSleepNoticeNeedsNoSettingsDatabaseAndARefusedBatchLeavesIt'),
    settings('TestAC20AnUnsetSettingMeansNoSettingsDatabase'),
    settings('TestAC21OnPostgresEachFailureRefusesTheStartAndCommitsNothing'),
  ),
)

void test(
  "AC-20: Egret's asleep answer on the served connector's sync is kept and reported as asleep_at",
  goProof(connector('TestAC20TheServedConnectorKeepsEgretsSleepNoticeAndReportsIt')),
)

void test(
  'AC-21: two runners together apply each migration once, in version order, each in one transaction',
  goProof(
    settings('TestAC21TwoRunnersTogetherApplyEachMigrationOnceInVersionOrder'),
    settings('TestAC21AFailedMigrationStopsThereAndTheNextStartGoesOn'),
    settings('TestAC21OnPostgresTheLockIsTakenAndEachFileAppliesOnceInOneTransaction'),
    settings('TestAC21OnPostgresEachFailureRefusesTheStartAndCommitsNothing'),
  ),
)

void test(
  'AC-35: a checksum mismatch refuses start and a newer stored version is never downgraded',
  goProof(
    settings('TestAC35AChecksumMismatchRefusesStartNamingTheVersion'),
    feed('TestAC35AChangedMigrationStopsTheStartAndANewerStoreDoesNot'),
    settings('TestAC35OnPostgresAChangedOrMissingChecksumRefusesAndANewerStoreStays'),
  ),
)

void test(
  'AC-36: no code path deletes or truncates stored audit records',
  goProof(settings('TestAC36NoCodePathDeletesOrTruncatesAuditRecords')),
)
