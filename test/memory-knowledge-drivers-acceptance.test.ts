import { test } from 'node:test'

import { goProof, optInProofs } from './go-proofs/runner.js'

const embedded = 'internal/store/embedded/'
const postgres = 'internal/store/postgres/'
const sqlstore = 'internal/store/sqlstore/'
const guard = 'cmd/guard/'
const step = 'internal/engine/knowledgestep/'
const kn = 'internal/knowledge/'
const syncs = 'internal/knowledge/syncs/'
const server = 'internal/server/'

optInProofs({
  'AC-1': [
    `${postgres}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnPostgres`,
    `${postgres}TestAC10AC19MemoryConformanceDriverChecksOnPostgres`,
  ],
  'AC-2': [
    `${embedded}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnTheEmbeddedStore`,
    `${sqlstore}TestAC2TheSharedSQLKnowledgeTablesPassTheDriverSuite`,
    `${postgres}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnPostgres`,
    `${postgres}TestAC10AC19MemoryConformanceDriverChecksOnPostgres`,
    `?${postgres}TestAC2Check7APostgresStoreWithVectorsGivesTheNearestPassagesFirst`,
  ],
  'AC-3': [
    `${embedded}TestAC3TheEmbeddedStoreDeclaresWordsOnly`,
    `?${postgres}TestAC3APostgresWithoutTheVectorExtensionDeclaresWordsOnlyAndSearchesByWords`,
  ],
  'AC-31': [
    `?${postgres}TestAC31AC33VectorsOfAnotherDimensionNeverMixIntoASet`,
    `?${postgres}TestAC31VectorsOfAnotherModelOfTheSameDimensionNeverMixIntoASetOnPostgres`,
  ],
  'AC-37': [`?${postgres}TestAC37ErasingASubjectLeavesNoVectorRowOnPostgres`],
  'AC-4': [`${postgres}TestAC4NoSubjectIDOrPersonalFieldIsInMemoryRecordsInClearOnPostgres`],
  'AC-15': [
    `${sqlstore}TestAC15TheWordsOfAQuestionAreLettersAndDigitsOnly`,
    `${embedded}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnTheEmbeddedStore`,
    `${postgres}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnPostgres`,
  ],
  'AC-5': [
    `${kn}TestAC5AC6AC32ADeclinedGoAheadEmbedsNothingFindsByWordsAndShowsTheSameReportAgain`,
  ],
  'AC-6': [
    `${kn}TestAC5AC6AC32ADeclinedGoAheadEmbedsNothingFindsByWordsAndShowsTheSameReportAgain`,
  ],
  'AC-32': [
    `${kn}TestAC5AC6AC32ADeclinedGoAheadEmbedsNothingFindsByWordsAndShowsTheSameReportAgain`,
  ],
  'AC-36': [`${kn}TestAC36AC28AnUnchangedSourceWritesNothingAndAStoppedSyncNeverPaysTwice`],
  'AC-28': [`${kn}TestAC36AC28AnUnchangedSourceWritesNothingAndAStoppedSyncNeverPaysTwice`],
  'AC-11': [`${kn}TestAC11ADocumentDeletedAtItsSourceIsNoLongerFound`],
  'AC-23': [`${kn}TestAC23APersonalValueIsNamedByDocumentAndKindNeverByValue`],
  'AC-24': [
    `${kn}TestAC24AC25AC42RefusedAndUnreadDocumentsAreNamedAndTheSyncGoesOn`,
    `${kn}TestAC24ALinkOutOfTheFolderIsRefusedAndNothingOutsideIsRead`,
  ],
  'AC-25': [`${kn}TestAC24AC25AC42RefusedAndUnreadDocumentsAreNamedAndTheSyncGoesOn`],
  'AC-42': [`${kn}TestAC24AC25AC42RefusedAndUnreadDocumentsAreNamedAndTheSyncGoesOn`],
  'AC-27': [`${kn}TestAC27AC56AnUnreachableSourceIsNamedTheOthersSyncAndTheEventHoldsCountsOnly`],
  'AC-56': [`${kn}TestAC27AC56AnUnreachableSourceIsNamedTheOthersSyncAndTheEventHoldsCountsOnly`],
  'AC-29': [`${syncs}TestAC29AC46OnlyAnOperatorSyncsAKnownSetAndOneSyncOfASetRunsAtATime`],
  'AC-17': [`${step}TestAC17AC45ASearchByMeaningFindsTheReturnsPassageAndMetersTheEmbeddingOnce`],
  'AC-22': [
    `${kn}TestAC22APersonalSetIsWordsOnlyUnlessItsClassDeclaresTheOverride`,
    `${step}TestAC49Check8FakesModeAndWordsOnlySetsNeverCallAModelForSearch`,
    `${step}TestAC22APersonalSetWithTheOverrideIsEmbedded`,
  ],
  'AC-33': [
    `${step}TestAC17AC45ASearchByMeaningFindsTheReturnsPassageAndMetersTheEmbeddingOnce`,
    `${step}TestAC33Check9AVectorOfTheWrongSizeOrAFailedCallSearchesByWords`,
    `?${postgres}TestAC31AC33VectorsOfAnotherDimensionNeverMixIntoASet`,
  ],
  'AC-45': [
    `${step}TestAC17AC45ASearchByMeaningFindsTheReturnsPassageAndMetersTheEmbeddingOnce`,
    `${guard}TestAC45OnlyTheGuardsOwnModelConnectionsEmbedAndOnlyWhenAModelIsPinned`,
  ],
  'AC-49': [`${step}TestAC49Check8FakesModeAndWordsOnlySetsNeverCallAModelForSearch`],
  'AC-43': [`${guard}TestAC43AC44GuardStoreSaysWhichDriversItGivesAndWhySearchByMeaningIsOff`],
  'AC-44': [
    `${guard}TestAC43AC44GuardStoreSaysWhichDriversItGivesAndWhySearchByMeaningIsOff`,
    `${postgres}TestAC22AnUnreachableServerIsASentenceThatNamesOnlyTheConnection`,
  ],
  'AC-51': [
    `${embedded}TestAC51AStoreFromBeforeKnowledgeMigratesInPlaceWithItsMemoryRecordsUnchanged`,
    `${postgres}TestAC51APostgresStoreFromBeforeKnowledgeMigratesInPlaceWithItsMemoryRecordsUnchanged`,
  ],
  'AC-54': [
    `${sqlstore}TestAC54ASearchGivesTheDefaultCandidatesAndNeverMoreThanTheMost`,
    `${embedded}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnTheEmbeddedStore`,
  ],
  'AC-7': [
    `${syncs}TestAC7AC52AScheduledSyncOverTheMonthBudgetEmbedsNothingAndSaysWhatWaitsAndWhy`,
    `${syncs}TestAC7AScheduledSyncWithinBudgetEmbedsTheNewAndSettlesItAndAModelChangeNeverReReadsAll`,
    `${server}TestAC7AC52ASyncRouteSyncsItsSetOnTheClockAndASyncStillRunningSkipsTheTime`,
  ],
  'AC-52': [
    `${syncs}TestAC7AC52AScheduledSyncOverTheMonthBudgetEmbedsNothingAndSaysWhatWaitsAndWhy`,
    `${server}TestAC7AC52ASyncRouteSyncsItsSetOnTheClockAndASyncStillRunningSkipsTheTime`,
  ],
  'AC-39': [
    `${kn}TestAC39AC10ReadableTypesAreTextMarkdownAndCSVAndEveryOtherTypeIsCountedNotRead`,
    `${kn}TestAC39WorkspaceFilesAreExportedAsTheTypesTheDriveFindingAdmits`,
  ],
})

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
