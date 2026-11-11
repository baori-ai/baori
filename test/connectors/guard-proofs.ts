/**
 * Which Go tests prove which acceptance criterion of the connector change, as package/TestName. paqad's ac-test-mapping
 * gate reads titles in .test.ts files and never scans _test.go, so connector-guard-acceptance.test.ts runs these by name.
 */
const engine = 'internal/engine/'
const grant = 'internal/engine/grant/'
const client = 'internal/mcp/client/'
const connector = 'internal/connector/'
const worker = 'internal/worker/'

export const connectorProofs: Record<string, string[]> = {
  'AC-16': [`${client}TestAc16AServerThatNeverAnswersEndsTheFetchAndTheCallAtTheLimit`],
  'AC-20': [
    `${grant}TestAc20AConnectorToolRunsLiveOnlyAsTheBuildCompiledIt`,
    `${engine}TestAc20TheLiveGuardRefusesAConnectorToolBeforeAnythingLeaves`,
  ],
  'AC-29': [`${client}TestAc29RequestsOfTheServerAreRefusedAndTheCallStillCompletes`],
  'AC-30': [`${client}TestAc30ARedirectIsNotFollowedAndTheOtherHostGetsNothing`],
  'AC-31': [
    `${client}TestAc31AnAnswerThatTheToolIsUnknownOrTheInputRefusedIsDrift`,
    `${connector}TestAc31ADriftedServerEndsTheCallWithTheSentenceToBuildAgain`,
    `${engine}TestAc31ADriftedServerFailsTheStepWithTheSentenceToBuildAgain`,
  ],
  'AC-32': [
    `${connector}TestAc32ACallWithNoUsableAnswerIsNotAStatedFailureAndIsSentOnce`,
    `${engine}TestAc32ALiveWriteWithNoUsableAnswerParksAsUnknownAndIsSentOnce`,
  ],
  'AC-33': [
    `${client}TestAc33AnAnswerAtOneMebibyteIsTakenAndOneOverItIsRefused`,
    `${connector}TestAc33AnAnswerMarkedAsAnErrorIsAStatedFailureWithTheServersTextUntrusted`,
    `${connector}TestAc33AnAnswerThatFailsThePinnedOutputSchemaIsRefusedWithoutItsBody`,
    `${engine}TestAc33AStatedFailureOfTheServerFailsTheStepAndMarksItsTextUntrusted`,
  ],
  'AC-34': [
    `${engine}TestAc34AConnectorToolThatRunsAndOneThatIsRefusedEachLeaveAnEvent`,
    `${engine}TestAc34TheEventSaysWhetherTheAnswerWasRecordedSchemaDerivedOrLive`,
    `${engine}TestAc34ALiveRefusalLeavesItsEventAndAToolTheProjectWroteLeavesNone`,
    `${engine}TestAc34NoInputValueMarkedSecretIsInAnyEventOfTheRun`,
    `${engine}TestAc34ALiveWriteThatParksAsUnknownLeavesItsEventAsFailed`,
    `${engine}TestAc34ALiveCallTheServerAnswersWithAnErrorLeavesItsEventWithoutTheServersWords`,
    `${engine}TestAc34ACallOnFakesThatFailsLeavesItsEventWithNoSource`,
    `${engine}TestAc34ACallTheLiveGuardRefusesLeavesOneEventAndItIsTheRefusal`,
  ],
  'AC-41': [
    `${grant}TestAc41AToolOfAnApiDescriptionOrAPackageIsRefusedLiveNamingItsConnection`,
    `${engine}TestAc41ALiveGuardRefusesAnApiDescriptionToolAndAPackageToolWithNoCallAndNoKeyRead`,
  ],
  'AC-58': [
    `${engine}TestAc58AStepThePlanMarksWriteRunsAndIsRecordedAsAWrite`,
    `${worker}TestAc58AMarkOfReadOrWriteInAWorkersAnswerIsNeverRead`,
  ],
}
