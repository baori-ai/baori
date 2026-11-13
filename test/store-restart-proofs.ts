/** The Go tests that prove each criterion of the durable store change, by package and name. */
export const storeProofs: Readonly<Record<string, readonly string[]>> = {
  'AC-1': [
    'internal/store/memory/TestStoreConformanceOnTheMemoryStore',
    'internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore',
    'internal/store/postgres/TestAC1AC22StoreConformanceOnPostgres',
  ],
  'AC-3': [
    'internal/store/embedded/TestAC3ASecondGuardOnTheSameFileIsRefusedByTheLock',
    'internal/store/embedded/TestAC3ACorruptHeaderStopsWithASentenceAndNeverStartsEmpty',
    'internal/store/embedded/TestAC3CommittedRecordsSurviveATornTail',
  ],
  'AC-4': [
    'internal/store/embedded/TestAC4AC25AnOlderStoreIsBackedUpThenMigratedForward',
    'internal/store/embedded/TestAC4AStoreAheadOfThisGuardIsRefusedAndLeftAsItIs',
  ],
  'AC-7': [
    'internal/engine/TestAC7AC13AC14ARunPausedAtItsApprovalFinishesAfterARestartAndIsAnsweredOnce',
  ],
  'AC-8': ['internal/store/embedded/TestAC8AC9NoSecretOrPersonalFieldIsInTheStoreFilesInClear'],
  'AC-11': ['cmd/guard/TestAC11ARunFoundRunningAtStartIsShownInterruptedAndNotResumed'],
  'AC-12': ['cmd/guard/TestAC12AFirstStartCreatesTheStoreFileAtTheCurrentVersion'],
  'AC-13': [
    'internal/engine/TestAC7AC13AC14ARunPausedAtItsApprovalFinishesAfterARestartAndIsAnsweredOnce',
  ],
  'AC-16': ['cmd/guard/TestAC16LiveModeRemembersACustomerAcrossAGuardRestart'],
  'AC-17': ['internal/engine/TestAC17OneThousandRunsOnTheEmbeddedStoreAnswerWithin50msAtP95'],
  'AC-18': [
    'internal/store/embedded/TestAC18AnErasedRecordIsGoneFromTheFileBytesBeforeEraseIsDone',
  ],
  'AC-20': ['cmd/guard/TestAC20AKeyAnApproverLinkAndSpendSurviveARestart'],
  'AC-21': ['internal/store/embedded/TestAC21AnAnswerTheStoreCannotWriteIsRefusedAndStaysPending'],
  'AC-24': ['cmd/guard/TestAC24TheGuardBuildsAsOneStaticBinaryWithoutCgo'],
  'AC-26': ['cmd/guard/TestAC26AStoreFolderNotInGitignoreIsRefusedWithTheFix'],
}
