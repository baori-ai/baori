import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { ciJob, ciJobsRunning } from './ci/checks.js'
import { goProof } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))

void test(
  'AC-65: 200 parallel reservations never overspend one month budget, kept in the run database across a restart',
  goProof(
    'internal/store/embedded/TestAC65TwoHundredParallelReservationsNeverOverspendOneMonthBudgetOnTheEmbeddedFile',
    'internal/store/embedded/TestAC65TheMonthSpendIsKeptAcrossAGuardRestart',
    'internal/store/sqlstore/spendtable/TestAC65AReservationThatDoesNotFitIsNotWritten',
  ),
)

void test('AC-65: the go-race job runs the same 200-way race against its Postgres server', () => {
  const job = ciJob('go-race')
  assert.ok(job.services?.postgres !== undefined, 'the go-race job has no Postgres server')
  assert.match(job.env?.BAORI_STORE_POSTGRES_URL ?? '', /^postgres:\/\//u)
  assert.deepEqual(ciJobsRunning('go-race'), ['go-race'])
  const suite = readFileSync(join(root, 'runtime/internal/store/postgres/spend_test.go'), 'utf8')
  assert.match(
    suite,
    /func TestAC65TwoHundredParallelReservationsNeverOverspendOneMonthBudgetOnPostgres/,
  )
})

void test(
  'AC-66: a repeated settle or release counts once, in the month of its reservation',
  goProof(
    'internal/store/embedded/TestAC66ARepeatedSettleOrReleaseCountsOnceInTheMonthOfItsReservationOnTheEmbeddedFile',
    'internal/store/sqlstore/spendtable/TestAC66ASettleWithNoCallCountsEveryTimeAndOneWithNoReservationOnce',
  ),
)

void test(
  'AC-67: an unreadable reservation or an unreachable store refuses every call of the month',
  goProof(
    'internal/store/sqlstore/spendtable/TestAC67AnUnreadableReservationRefusesEveryCallOfItsMonth',
    'internal/store/sqlstore/spendtable/TestAC67AStoreThatCannotBeReachedRefusesEveryWriteAndRead',
  ),
)

void test(
  'AC-68: months older than the last twelve are pruned in batches',
  goProof(
    'internal/store/sqlstore/spendtable/TestAC68MonthsOlderThanTheLastTwelveArePruned',
    'internal/store/sqlstore/spendtable/TestAC68PruningRunsInBatchesUntilEveryOldMonthIsGone',
  ),
)

void test(
  'AC-69: a guard on a durable store keeps its month spend in the run database and writes no spend file',
  goProof(
    'cmd/guard/TestAC69AGuardOnADurableStoreKeepsItsMonthSpendInTheRunDatabaseAndWritesNoSpendFile',
    'cmd/guard/TestAC10AGuardWithLiveModelsKeepsItsMonthSpendInTheSpendRecord',
  ),
)

void test(
  'AC-70: a step down from the month spend version is refused while spend is kept',
  goProof(
    'internal/store/embedded/TestAC70AStepDownFromTheMonthSpendVersionIsRefusedWhileSpendIsKept',
    'internal/store/sqlstore/spendtable/TestAC70TheMonthSpendVersionStepsDownOnlyWhenNoSpendIsKept',
  ),
)
