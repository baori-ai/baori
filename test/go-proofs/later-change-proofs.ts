import { deployPinProofs } from './deploy-pin-proofs.js'
import { egretChainProofs } from './egret-chain-proofs.js'
import { securityDebtProofs } from './security-debt-proofs.js'
import { unlockEgretProofs } from './unlock-egret-proofs.js'

/**
 * The rows of the table of proving tests in guard-acceptance-proofs.ts that later changes add, as package/TestName,
 * merged into the rows of the same id there so the table stays equal to the @obligation tags: the A8 streaming change
 * (lambdaStreamProofs), the contracts and signing change (contractsProofs), the Egret chain change
 * (egretChainProofs), the Egret unlock change (unlockEgretProofs), the pinned deploy changes (deployPinProofs) and the
 * security debt change (securityDebtProofs).
 */
const lambdaStreamProofs: Record<string, string[]> = {
  'AC-1': [
    'internal/drivers/aws/lambdart/TestAC1AFunctionAddressRequestReachesTheGuardWithItsKeyAndWithoutSigningOrHopHeaders',
  ],
  'AC-2': [
    'internal/drivers/aws/lambdart/TestAC2TheAnswerStreamsAsThePreludeTheSeparatorAndEachPieceAsItArrives',
  ],
  'AC-3': [
    'internal/drivers/aws/lambdart/TestAC3TheGuardStatusContentTypeAndCookiesTravelInThePrelude',
  ],
  'AC-4': [
    'internal/drivers/aws/lambdart/TestAC4AFailureMidStreamEndsWithFixedTrailersAndNoSecret',
  ],
  'AC-5': [
    'internal/drivers/aws/lambdart/TestAC5ACleanEndCarriesNoTrailersAndTheLoopAsksForTheNextInvocation',
  ],
  'AC-6': [
    'internal/drivers/aws/lambdart/TestAC6OnlyTheWarmUpPingGetsTheFixedAnswerBufferedAndItNeverReachesTheGuard',
  ],
  'AC-7': [
    'internal/drivers/aws/lambdart/TestAC7AnUnreachableGuardIsReportedAsAnInvocationErrorWithNoStream',
  ],
  'AC-8': [
    'internal/drivers/aws/lambdart/TestAC8TheStreamEndsBeforeTheDeadlineWithTheTimeLimitTrailers',
  ],
  'AC-9': [
    'internal/server/TestAC9ALoopbackCallAProxyMarkedIsNotLocal',
    'internal/server/TestAC9EachProxiedCallerHasItsOwnTicketBucketAndTheHeaderFromAfarIsIgnored',
  ],
  'AC-10': [
    'internal/drivers/aws/driver/TestAC10EveryDeployLeavesTheLiveAliasItsStreamingAddressSignedWithIAMAndOpensItToNobodyElse',
    'internal/drivers/aws/lambda/TestAC10AFunctionAddressSetWrongIsSetBackToIAMAndStreaming',
  ],
  'AC-12': ['cmd/bootstrap/TestAC12TheServerModeLogsBothUpAndLivesAsLongAsTheGuard'],
}

const contractsProofs: Record<string, string[]> = {
  'AC-6': ['internal/contract/TestEmbeddedCopiesMatchPackagesContract'],
  'AC-8': ['internal/contract/TestResearchExamplesValidate'],
  'AC-9': [
    'internal/contract/TestAPassFixtureDecodesIntoTheGeneratedTypes',
    'internal/contract/TestCommittedTypesEqualAFreshRunOfTheGenerator',
  ],
  'AC-12': ['internal/contract/TestEveryConformanceFixtureGetsItsExpectedWriterAndReaderResult'],
  'AC-13': [
    'internal/contract/TestGeneratorFailsClosed',
    'internal/contract/gen/TestAKeywordTheGeneratorDoesNotKnowFailsTheRun',
  ],
  'AC-20': ['internal/dsse/TestP256Verifies'],
  'AC-21': ['internal/dsse/TestRSA2048Verifies'],
  'AC-22': ['internal/dsse/keyless/TestKeylessVerifiesOffline'],
  'AC-23': ['internal/dsse/TestAC23AKeyOutsideTheSetIsWrongKey'],
  'AC-24': ['internal/dsse/TestAC24OneChangedPayloadByteIsChangedBytes'],
  'AC-25': ['internal/dsse/TestAC25WrongPayloadTypeIsCheckedBeforeTheParse'],
  'AC-26': ['internal/dsse/keyless/TestRootExpiryBoundary'],
  'AC-27': ['internal/dsse/keyless/TestRootOnlyMovesForward'],
  'AC-28': ['internal/dsse/keyless/TestIdentityIsExact'],
  'AC-29': [
    'internal/dsse/TestKeyBoundaries',
    'internal/dsse/TestNewKeySetRefusesKeysThatDoNotFitTheirScheme',
  ],
  'AC-30': ['internal/dsse/TestTheKeyEntryPinsTheScheme'],
  'AC-31': ['internal/dsse/TestAC31MalformedAndJWSAreRefusedByName'],
  'AC-32': ['internal/dsse/TestEveryCodeHasAKitCase'],
  'AC-33': [
    'internal/dsse/TestTSKitVerifiesInGo',
    'internal/dsse/keyless/TestTSKitKeylessCasesVerifyInGo',
  ],
  'AC-35': ['internal/dsse/TestRefusalAuditLine'],
  'AC-36': [
    'internal/dsse/TestGoModRequiresOnlyTheAllowedModules',
    'internal/dsse/TestImportBoundaries',
  ],
  'AC-37': [
    'internal/dsse/keyless/TestShippedRootIsTheCopy',
    'internal/dsse/keyless/TestSigstoreGoIsAnExactPin',
  ],
  'AC-53': ['internal/egret/conformance/TestGoTypesMatchProtocolSchemas'],
  'AC-54': [
    'internal/egret/conformance/TestKitVerdicts',
    'internal/egret/conformance/TestRunnerRefusalClasses',
  ],
  'SEAM-go': [
    'internal/dsse/TestEnvelopeJSONMatchesCommonJSON',
    'internal/dsse/TestRefusalCodesEqualCommonJSON',
    'internal/dsse/TestSchemesEqualCommonJSON',
  ],
}

/** The table with the rows of the later changes merged into it, each id keeping its earlier tests first. */
export function withLaterChangeProofs(table: Record<string, string[]>): Record<string, string[]> {
  const merged = { ...table }
  for (const rows of [
    lambdaStreamProofs,
    contractsProofs,
    egretChainProofs,
    unlockEgretProofs,
    deployPinProofs,
    securityDebtProofs,
  ])
    for (const [id, names] of Object.entries(rows)) merged[id] = [...(merged[id] ?? []), ...names]
  return merged
}
