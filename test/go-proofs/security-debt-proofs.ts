/**
 * The rows of the table of proving tests that the security debt and run engine gaps change adds, as package/TestName,
 * merged into the rows of the same id so the table stays equal to the @obligation tags of the Go tests.
 */
export const securityDebtProofs: Record<string, string[]> = {
  'AC-22': [
    'internal/store/dataapi/TestAC22BeginTransactionRetriesOn503',
    'internal/store/dataapi/TestAC22RetriesOnlyUnsentOrReadCallsWithCause',
  ],
  'AC-23': [
    'internal/store/dataapi/TestAC23ALostCommitReplyIsReportedAsOutcomeUnknown',
    'internal/store/dataapi/TestAC23AWriteSentOnceIsNeverResent',
  ],
  'AC-24': ['internal/store/dataapi/TestAC24ErrorWrapsCauseBesideUnreachable'],
  'AC-25': ['internal/store/dataapi/TestAC25ResumeBudgetAndRetryCapAreSeparate'],
  'AC-26': ['cmd/guard/memoryerase/TestAC26ThePreviousKeyPartShowsAndErasesTheOtherKeysRecords'],
  'AC-27': ['cmd/guard/memoryerase/TestAC27SaltGatedRefusesUntilTheSaltIsSet'],
  'AC-39': [
    'internal/engine/heldctx/TestAC39ItemCarriesTheFullContextOrNamesTheHeldOne',
    'internal/engine/heldctx/TestAC39SendResendsTheContextThenSendsItWhole',
  ],
  'INV-11': ['internal/engine/heldctx/TestINV11DropTellsTheWorkerOnlyWhenItHoldsSomething'],
  'SD-00': ['internal/engine/TestAC1ContextSeamKeepsTheFullSnapshot'],
  'SD-04': ['internal/server/TestAC14OperatorMarkGrantsControlsOnlyInsideTheWindow'],
  'SD-05': ['cmd/connector/TestAC17HeldCheckFailsClosedWhenADigestIsDeclared'],
  'SD-10': ['internal/engine/TestAC31BranchAndGroupSplitEntriesStayOpenUnderTheirDecisions'],
}
