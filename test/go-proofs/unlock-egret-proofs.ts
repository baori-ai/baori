/**
 * The rows of the table of proving tests that the Egret unlock change adds, as package/TestName, merged into the rows
 * of the same id so the table stays equal to the @obligation tags of the Go tests.
 */
export const unlockEgretProofs: Record<string, string[]> = {
  'AC-3': ['internal/contract/TestNoEnvironmentRunsAboveThePlan'],
  'AC-8': ['internal/contract/TestTheRoadSchemasCheckInGo'],
  'AC-44': ['internal/testenv/TestUE31SendItToMeDeliversOnlyToThePersonAndOnlyInsideTheReach'],
  'AC-46': ['cmd/guard/framewire/TestUE33AFeedWithNoCallsAdmitsNoCall'],
  'AC-47': [
    'internal/testenv/TestUE34ACheckedConnectionStaysCheckedAfterARestartAndCountsNameNoConnector',
  ],
  'AC-59': ['internal/contract/TestCallsMustNameEnvironmentsOfThePolicyOnce'],
  'UE-04': ['internal/dsse/TestPayloadTypesEqualCommonJSON'],
  'UE-30': [
    'internal/testenv/TestRecipientsOfReadsToCcAndBcc',
    'internal/testenv/TestUE30AClosedFeedReachesNoNamedPersonDomainOrSystem',
    'internal/testenv/TestUE30AWholePublicWebmailDomainIsRefusedAndASingleAddressIsNot',
    'internal/testenv/TestUE30ListedSystemsMayBeCalledAndOthersMayNot',
    'internal/testenv/TestUE30ReachIsThePeopleDocumentListedDomainsAndMembers',
    'internal/testenv/TestUE30ReplacingThePeopleDocumentHoldsTheOldPersonAndNoDocumentHoldsEveryName',
  ],
  'UE-31': [
    'internal/testenv/TestACountsFileThatCannotBeWrittenIsLoggedAndNeverRefusesAMessage',
    'internal/testenv/TestAHeldFileThatVanishedOrCannotBeReadIsRefused',
    'internal/testenv/TestAMessageWithNoRecipientIsHeldAndAFailingStoreOrCountsFileIsReported',
    'internal/testenv/TestStoreErrorsAreRefusedNotPanics',
    'internal/testenv/TestUE31OnlyCountsLeaveTheGuard',
  ],
  'UE-32': [
    'internal/testenv/TestUE32ACeilingBelowAThousandCountsAndARestartKeepsTheDay',
    'internal/testenv/TestUE32RealCopySystemsKeepMetadataOnlyLogs',
  ],
  'UE-33': [
    'cmd/guard/framewire/TestUE33AProductionRuntimeIsLeftAloneAndAClosedFeedFailsClosed',
    'internal/peers/TestClosingAnOpenListIsLogged',
    'internal/peers/TestFailClosedAndLastVerifiedList',
    'internal/peers/TestListConfig',
  ],
  'UE-35': ['cmd/deploy/TestDeployRerunAndEstimate'],
}
