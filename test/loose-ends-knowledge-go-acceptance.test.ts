import { test } from 'node:test'

import { goProof, optInProof } from './go-proofs/runner.js'

const syncs = (name: string): string => `internal/knowledge/syncs/${name}`
const sqlstore = (name: string): string => `internal/store/sqlstore/${name}`
const embedded = (name: string): string => `internal/store/embedded/${name}`
const postgres = (name: string): string => `internal/store/postgres/${name}`
const knowledgestep = (name: string): string => `internal/engine/knowledgestep/${name}`

void test(
  'AC-46, TD-01M7AQ8TP1SJ5C8BKCFR88X0NY: sync-plans-reread-on-model-change, one plan row per set in SQLite, replaced on a further change and removed on completion',
  goProof(
    syncs('TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC46SyncPlansReReadOnModelChange'),
    syncs('TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC46APinnedModelChangedBackForgetsThePlan'),
    syncs(
      'TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC46AReReadStoreThatDoesNotAnswerFailsTheSyncAndKeepsTheOldSet',
    ),
    sqlstore(
      'TestAC46OneReReadRowPerSetIsReplacedOnAFurtherChangeAndRemovedWhenTheSwitchCompletes',
    ),
    sqlstore('TestAC46AReReadChangeTheDatabaseRefusesChangesNothing'),
  ),
)

void test(
  'AC-46: on Postgres a model change plans the re-read and a restart resumes the one plan (opt-in server)',
  optInProof(
    postgres('TestAC46OnPostgresSyncPlansReReadOnModelChangeAndARestartResumesTheOnePlan'),
  ),
)

void test(
  'AC-47, TD-01M7AQ8TP1SJ5C8BKCFR88X0NY: the version is additive, the previous release opens the stepped down store, and a rollback forgets a pending re-read the next sync plans again',
  goProof(
    sqlstore('TestAC47TheReReadVersionOnlyAddsATableAndItsWayDownDropsIt'),
    embedded(
      'TestAC47TheEmbeddedReReadVersionStepsDownSoThePreviousReleaseOpensTheStoreAndForgetsThePlan',
    ),
    syncs(
      'TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC47ARollbackForgetsAPendingReReadAndTheNextSyncPlansItAgain',
    ),
  ),
)

void test(
  'AC-47: on Postgres the re-read version steps down and the previous release opens the store (opt-in server)',
  optInProof(
    postgres('TestAC47OnPostgresTheReReadVersionStepsDownAndThePreviousReleaseOpensTheStore'),
  ),
)

void test(
  'AC-48, TD-01M7AQ8TP1SJ5C8BKCFR88X0NY: a large re-read runs in resumable batches and the old vectors answer until the switch',
  goProof(
    syncs(
      'TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC48ALargeReReadRunsInResumableBatchesAndTheOldVectorsServe',
    ),
    knowledgestep(
      'TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC48TheOldVectorsAnswerWhileTheStoreKeepsAReReadPlanned',
    ),
  ),
)

void test(
  'AC-48: on Postgres with vectors the old vectors answer until the switch writes the new ones (opt-in server)',
  optInProof('?' + postgres('TestAC48OnPostgresTheOldVectorsAnswerUntilTheSwitchWritesTheNewOnes')),
)
