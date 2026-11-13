import { optInProofs } from './go-proofs/runner.js'

const embedded = 'internal/store/embedded/'
const postgres = 'internal/store/postgres/'
const sqlstore = 'internal/store/sqlstore/'
const guard = 'cmd/guard/'
const step = 'internal/engine/knowledgestep/'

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
  'AC-31': [`?${postgres}TestAC31AC33VectorsOfAnotherDimensionNeverMixIntoASet`],
  'AC-37': [`?${postgres}TestAC37ErasingASubjectLeavesNoVectorRowOnPostgres`],
  'AC-4': [`${postgres}TestAC4NoSubjectIDOrPersonalFieldIsInMemoryRecordsInClearOnPostgres`],
  'AC-15': [
    `${sqlstore}TestAC15TheWordsOfAQuestionAreLettersAndDigitsOnly`,
    `${embedded}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnTheEmbeddedStore`,
    `${postgres}TestAC2AC15AC54KnowledgeConformanceDriverChecksOnPostgres`,
  ],
  'AC-17': [`${step}TestAC17AC45ASearchByMeaningFindsTheReturnsPassageAndMetersTheEmbeddingOnce`],
  'AC-22': [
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
})
