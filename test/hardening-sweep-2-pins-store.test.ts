import { test } from 'node:test'

import { goProof, optInProof } from './go-proofs/runner.js'

const pins = 'internal/connector/TestTD01M75EVDNA'
const door = 'internal/door/'
const spend = 'internal/store/spend/TestTD01M72PCRCW'
const postgres = 'internal/store/postgres/'
const memoryShared = 'internal/store/memory/TestStoreConformanceOnTheMemoryStore/'
const embeddedShared = 'internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore/'

/** Both proofs, each named at load so it joins the one batched go test run. */
function both(offline: () => Promise<void>, server: () => Promise<void>): () => Promise<void> {
  return async () => {
    await offline()
    await server()
  }
}

void test(
  'AC-21: given an MCP server whose tools differ from the pinned hashes, when a live guard starts, then that connection is refused, the diff and the accept command are printed, the other connections start, and a matching server starts as before',
  goProof(
    `${pins}Ac21AServerWhoseToolsDifferFromThePinsIsRefusedAndTheOthersStart`,
    `${pins}ToolHashMatchesTheBuildsToolHash`,
    `${pins}EveryKindOfChangeIsNamed`,
  ),
)

void test(
  'AC-22: given a refused connection, when the operator runs baori connections:accept <name> and restarts the guard, then the connection starts',
  goProof(`${pins}Ac22AnAcceptedListAndARestartStartTheConnection`),
)

void test(
  'AC-23: given an MCP server that cannot be reached at live start, when the guard starts, then that connection is refused until a restart and the other connections start',
  goProof(`${pins}Ac23AServerThatCannotBeReachedAtStartIsRefusedUntilARestart`),
)

void test(
  'AC-24: given a pinned tool whose connection uses env() values or a token, when a mismatch is printed, then the diff contains no env() value and no token',
  goProof(`${pins}Ac24TheDiffNamesNoKeyValue`),
)

void test(
  "TD-01M75EVDNA: A live guard does not compare an MCP server's tools with the pinned hashes at start",
  goProof(
    `${pins}Ac21AServerWhoseToolsDifferFromThePinsIsRefusedAndTheOthersStart`,
    `${pins}Ac23AServerThatCannotBeReachedAtStartIsRefusedUntilARestart`,
  ),
)

void test(
  'AC-25: given two guards on one Postgres store, when both receive the same repeat key at once, then exactly one run starts and the other gets 409 with a sentence',
  both(
    goProof(
      `${door}TestTD01M75WA8BMAc25TwoGuardsOnOneStoreStartOneRunAndTheOtherIsTold409`,
      `${memoryShared}22_TD-01M75WA8BM_AC-25_of_two_guards_claiming_one_repeat_key_exactly_one_claims_it`,
      'internal/store/sqlstore/TestTD01M75WA8BMARepeatScopeWithANULIsKeptAsHexWhereTextRefusesIt',
    ),
    optInProof(`${postgres}TestAC1AC22StoreConformanceOnPostgres`),
  ),
)

void test(
  'AC-26: given a guard that has recorded a repeat and spent a bucket, when it restarts on the same store, then the repeat replays the first run and the bucket is not refilled',
  goProof(
    `${door}TestTD01M75WA8BMAc26ARestartOnTheSameStoreReplaysTheFirstRun`,
    `${door}TestTD01M75WA8Y1Ac26Ac27TwoLimitersOnOneStoreAdmitOneBurstAndARestartDoesNotRefill`,
    `${embeddedShared}25_TD-01M75WA8Y1_AC-26_a_spent_bucket_is_not_refilled_and_a_repeat_replays_after_a_reopen`,
  ),
)

void test(
  'AC-27: given two limiters on one store, when both take from one bucket, then together they admit only one burst',
  both(
    goProof(
      `${door}TestTD01M75WA8Y1Ac26Ac27TwoLimitersOnOneStoreAdmitOneBurstAndARestartDoesNotRefill`,
      `${memoryShared}24_TD-01M75WA8Y1_AC-27_two_guards_taking_from_one_bucket_admit_one_burst`,
    ),
    optInProof(`${postgres}TestAC1AC22StoreConformanceOnPostgres`),
  ),
)

void test(
  'AC-28: given two spend books on one spend file, when both reserve against the month total at once, then they cannot both pass it, and when a write fails part way, then the file is cut back to the last good line and stays readable',
  goProof(
    `${spend}Ac28TwoBooksOnOneFileCannotBothPassTheMonthTotal`,
    `${spend}Ac28TwoBooksRacingOneMonthTotalAdmitOne`,
    `${spend}Ac28AWriteThatFailsPartWayIsCutBackAndTheRecordStaysReadable`,
  ),
)

void test(
  'AC-29: given a durable store that cannot be reached, when a write needs a repeat or limit check, then the guard answers 503 with a plain reason and nothing is sent',
  goProof(
    `${door}TestTD01M75WA8BMAc29AStoreThatCannotBeReachedRefuses503AndStartsNothing`,
    `${door}TestTD01M75WA8Y1Ac29ALimitTheStoreCannotCheckRefuses503`,
  ),
)

void test(
  'AC-30: given a guard with no durable store configured, when it starts, then it prints one warning that repeats and limits are neither shared nor kept across a restart, and it otherwise behaves as today',
  goProof('cmd/guard/TestTD01M75WA8BMAc30AGuardWithNoDurableStoreWarnsOnceAtStart'),
)

void test(
  'AC-31: given a store migrated to schema version 4, when the down migration runs or an older guard opens the store and the spend file, then the buckets table is removed or ignored, and the spend file is still read correctly because its format did not change',
  both(
    goProof(
      'internal/store/embedded/TestTD01M75WA8Y1Ac31TheDownMigrationRemovesTheBucketsSoAnOlderGuardOpensTheStore',
      'internal/store/sqlstore/TestTD01M75WA8Y1Ac31AStoreStepsDownFromVersionFourOnlyAndDropsTheBuckets',
      `${spend}Ac31ASpendFileFromBeforeTheLockIsReadAndWrittenInTheSameFormat`,
    ),
    optInProof(
      `${postgres}TestTD01M75WA8Y1Ac31APostgresStoreStepsDownToVersionThreeWithoutItsBuckets`,
    ),
  ),
)

void test(
  'TD-01M75WA8BM: Repeat records live in guard memory only',
  goProof(
    `${door}TestTD01M75WA8BMAc25TwoGuardsOnOneStoreStartOneRunAndTheOtherIsTold409`,
    `${door}TestTD01M75WA8BMAc26ARestartOnTheSameStoreReplaysTheFirstRun`,
  ),
)

void test(
  'TD-01M75WA8Y1: Rate limit buckets live in guard memory only',
  goProof(
    `${door}TestTD01M75WA8Y1Ac26Ac27TwoLimitersOnOneStoreAdmitOneBurstAndARestartDoesNotRefill`,
  ),
)

void test(
  'TD-01M72PCRCW: Spend record: no cross-process lock, and a failed partial write makes the record unreadable on next load',
  goProof(
    `${spend}Ac28TwoBooksOnOneFileCannotBothPassTheMonthTotal`,
    `${spend}Ac28AWriteThatFailsPartWayIsCutBackAndTheRecordStaysReadable`,
  ),
)
