import { test } from 'node:test'

import { goProof, optInProof } from './go-proofs/runner.js'

const embedded = 'internal/store/embedded/'
const postgres = 'internal/store/postgres/'
const sqlstore = 'internal/store/sqlstore/'
const guard = 'cmd/guard/'
const step = 'internal/engine/knowledgestep/'
const kn = 'internal/knowledge/'
const syncs = 'internal/knowledge/syncs/'
const server = 'internal/server/'
const connector = 'internal/connector/'

const conformanceOnPostgres = `${postgres}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnPostgres`
const memoryOnPostgres = `${postgres}TestAC10AC19MemoryConformanceDriverChecksOnPostgres`
const conformanceOnEmbedded = `${embedded}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnTheEmbeddedStore`
const declinedGoAhead = `${kn}TestAC5AC6AC32ADeclinedGoAheadEmbedsNothingFindsByWordsAndShowsTheSameReportAgain`
const neverPaysTwice = `${kn}TestAC36AC28AnUnchangedSourceWritesNothingAndAStoppedSyncNeverPaysTwice`
const refusedAndUnread = `${kn}TestAC24AC25AC42RefusedAndUnreadDocumentsAreNamedAndTheSyncGoesOn`
const unreachableSource = `${kn}TestAC27AC56AnUnreachableSourceIsNamedTheOthersSyncAndTheEventHoldsCountsOnly`
const byMeaning = `${step}TestAC17AC45ASearchByMeaningFindsTheReturnsPassageAndMetersTheEmbeddingOnce`
const fakesNeverEmbed = `${step}TestAC49Check8FakesModeAndWordsOnlySetsNeverCallAModelForSearch`
const otherDimension = `?${postgres}TestAC31AC33VectorsOfAnotherDimensionNeverMixIntoASet`
const doctorSays = `${guard}TestAC43AC44GuardStoreSaysWhichDriversItGivesAndWhySearchByMeaningIsOff`
const overBudget = `${syncs}TestAC7AC52AScheduledSyncOverTheMonthBudgetEmbedsNothingAndSaysWhatWaitsAndWhy`
const syncRoute = `${server}TestAC7AC52ASyncRouteSyncsItsSetOnTheClockAndASyncStillRunningSkipsTheTime`

void test(
  'AC-1: the Postgres conformance runs report themselves skipped offline, never passed',
  optInProof(conformanceOnPostgres, memoryOnPostgres),
)

void test(
  'AC-2: memory and knowledge pass their driver checks on the shared tables and on Postgres',
  optInProof(
    conformanceOnEmbedded,
    `${sqlstore}TestAC2TheSharedSQLKnowledgeTablesPassTheDriverSuite`,
    conformanceOnPostgres,
    memoryOnPostgres,
    `?${postgres}TestAC2Check7APostgresStoreWithVectorsGivesTheNearestPassagesFirst`,
  ),
)

void test(
  'AC-3: a store with no vectors declares words only and searches by words',
  optInProof(
    `${embedded}TestAC3TheEmbeddedStoreDeclaresWordsOnly`,
    `?${postgres}TestAC3APostgresWithoutTheVectorExtensionDeclaresWordsOnlyAndSearchesByWords`,
  ),
)

void test(
  'AC-4: no subject id or personal field is in memory records in clear on Postgres',
  optInProof(`${postgres}TestAC4NoSubjectIDOrPersonalFieldIsInMemoryRecordsInClearOnPostgres`),
)

void test('AC-5: a declined go-ahead embeds nothing and stores no vector', goProof(declinedGoAhead))

void test(
  'AC-6: a sync run again with nothing changed shows the same report and cost',
  goProof(declinedGoAhead),
)

void test(
  'AC-7: a scheduled sync embeds nothing beyond its budget and a model change never re-reads all',
  goProof(
    overBudget,
    `${syncs}TestAC7AScheduledSyncWithinBudgetEmbedsTheNewAndSettlesItAndAModelChangeNeverReReadsAll`,
    syncRoute,
  ),
)

void test(
  'AC-11: a document deleted at its source is no longer found after the next sync',
  goProof(`${kn}TestAC11ADocumentDeletedAtItsSourceIsNoLongerFound`),
)

void test(
  'AC-15: the words of a search travel only as a bound parameter on both backends',
  optInProof(
    `${sqlstore}TestAC15TheWordsOfAQuestionAreLettersAndDigitsOnly`,
    conformanceOnEmbedded,
    conformanceOnPostgres,
  ),
)

void test(
  'AC-17: a search by meaning finds the returns passage and meters the embedding',
  goProof(byMeaning),
)

void test(
  'AC-22: a personal set is searched by words only unless its class declares the override',
  goProof(
    `${kn}TestAC22APersonalSetIsWordsOnlyUnlessItsClassDeclaresTheOverride`,
    fakesNeverEmbed,
    `${step}TestAC22APersonalSetWithTheOverrideIsEmbedded`,
  ),
)

void test(
  'AC-23: the sync report names a personal value by document and kind, never by value',
  goProof(`${kn}TestAC23APersonalValueIsNamedByDocumentAndKindNeverByValue`),
)

void test(
  'AC-24: a refused document is named and nothing outside the folder is read',
  goProof(refusedAndUnread, `${kn}TestAC24ALinkOutOfTheFolderIsRefusedAndNothingOutsideIsRead`),
)

void test(
  'AC-25: a document the guard must refuse is refused by the sync',
  goProof(refusedAndUnread),
)

void test(
  'AC-27: an unreachable source is named as failed and the others still sync',
  goProof(unreachableSource),
)

void test(
  'AC-28: a stopped sync leaves the set searchable and the rerun never pays twice',
  goProof(neverPaysTwice),
)

void test(
  'AC-29: only one sync of a set runs at a time',
  goProof(`${syncs}TestAC29AC46OnlyAnOperatorSyncsAKnownSetAndOneSyncOfASetRunsAtATime`),
)

void test(
  'AC-30: a planned re-read answers from the old copy until it switches in one step',
  goProof(
    `${step}TestAC30APlannedReReadAnswersFromTheOldCopyThenSwitchesInOneStep`,
    `${step}TestAC30AReReadThatWasNeverPlannedCannotBeReadOrCompleted`,
  ),
)

void test(
  'AC-31: a sync or a search under another embedding model than the set holds is refused',
  goProof(
    `${sqlstore}TestAC31AStoreRefusesADocumentEmbeddedWithAnotherModelThanItsSetHolds`,
    `${sqlstore}TestAC31AStoreSaysWhichModelASetsVectorsWereMadeWith`,
    `${sqlstore}TestAC31ASetWhoseEveryDocumentIsReEmbeddedTakesTheNewModel`,
    `${sqlstore}TestAC31ASetWithNoDocumentLeftHoldsNoModel`,
    `${kn}TestAC31ASyncUnderAChangedModelIsRefusedAndKeepsTheVectorsOfOneModel`,
    `${step}TestAC31ASearchOfASetPinnedToAnotherModelThanItsStoredVectorsIsRefused`,
    `${step}TestAC31ASearchOfASetPinnedToTheModelItsVectorsWereMadeWithRuns`,
  ),
)

void test(
  'AC-31: vectors of another model or dimension never mix into a set on Postgres',
  optInProof(
    otherDimension,
    `?${postgres}TestAC31VectorsOfAnotherModelOfTheSameDimensionNeverMixIntoASetOnPostgres`,
  ),
)

void test('AC-32: a document new in a declined sync is found by words', goProof(declinedGoAhead))

void test(
  'AC-33: an embedding is metered once and a vector of the wrong dimension is refused',
  optInProof(
    byMeaning,
    `${step}TestAC33Check9AVectorOfTheWrongSizeOrAFailedCallSearchesByWords`,
    otherDimension,
  ),
)

void test(
  'AC-34: a rate-limited source is waited for, retried a bounded number of times and timed out',
  goProof(
    `${connector}TestAC34ARateLimitedSourceIsWaitedForAsToldAndRetriedABoundedNumberOfTimes`,
    `${connector}TestAC34ACallThatDoesNotAnswerStopsAtItsTimeout`,
    `${connector}TestAC34ARateLimitWaitsOnTheClockAndAStoppedWaitEndsTheCall`,
  ),
)

void test('AC-36: an unchanged source writes and embeds nothing', goProof(neverPaysTwice))

void test(
  'AC-37: erasing a subject leaves no vector row on Postgres',
  optInProof(`?${postgres}TestAC37ErasingASubjectLeavesNoVectorRowOnPostgres`),
)

void test(
  'AC-39: a type the finding does not admit is counted as not read',
  goProof(
    `${kn}TestAC39AC10ReadableTypesAreTextMarkdownAndCSVAndEveryOtherTypeIsCountedNotRead`,
    `${kn}TestAC39WorkspaceFilesAreExportedAsTheTypesTheDriveFindingAdmits`,
  ),
)

void test('AC-42: a revoked source is named and the sync goes on', goProof(refusedAndUnread))

void test('AC-43: the guard says why search by meaning is off', goProof(doctorSays))

void test(
  'AC-44: no report or error prints the connection string or password',
  optInProof(
    doctorSays,
    `${postgres}TestAC22AnUnreachableServerIsASentenceThatNamesOnlyTheConnection`,
  ),
)

void test(
  'AC-45: only the guard calls the embedding provider',
  goProof(
    byMeaning,
    `${guard}TestAC45OnlyTheGuardsOwnModelConnectionsEmbedAndOnlyWhenAModelIsPinned`,
  ),
)

void test(
  'AC-49: fakes mode and words-only sets never call a model for search',
  goProof(fakesNeverEmbed),
)

void test(
  'AC-51: a store from before knowledge migrates in place with its memory records unchanged',
  optInProof(
    `${embedded}TestAC51AStoreFromBeforeKnowledgeMigratesInPlaceWithItsMemoryRecordsUnchanged`,
    `${postgres}TestAC51APostgresStoreFromBeforeKnowledgeMigratesInPlaceWithItsMemoryRecordsUnchanged`,
  ),
)

void test(
  'AC-52: the skipped passages and their reason are visible',
  goProof(overBudget, syncRoute),
)

void test(
  'AC-54: a driver search gives at most the limit',
  goProof(
    `${sqlstore}TestAC54ASearchGivesTheDefaultCandidatesAndNeverMoreThanTheMost`,
    conformanceOnEmbedded,
  ),
)

void test('AC-56: the sync event carries counts and outcomes only', goProof(unreachableSource))
