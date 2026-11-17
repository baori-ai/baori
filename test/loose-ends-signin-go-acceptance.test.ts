import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const signing = (name: string): string => `internal/signing/${name}`
const callers = (name: string): string => `internal/callers/${name}`
const consoleSignIn = (name: string): string => `internal/callers/console/${name}`
const door = (name: string): string => `internal/door/${name}`
const approvers = (name: string): string => `internal/approvers/${name}`
const server = (name: string): string => `internal/server/${name}`
const guard = (name: string): string => `cmd/guard/${name}`
const engine = (name: string): string => `internal/engine/${name}`
const answering = (name: string): string => `internal/engine/answering/${name}`
const channels = (name: string): string => `internal/channels/${name}`

void test(
  'AC-19, TD-01M6TWBPZVVWACE7A3FR5DWQ1W: user-token-wrong-signature-audience-expiry-refused, at and one second past each limit',
  goProof(
    signing('TestAC19BothAllowedAlgorithmsVerifyUnderTheirOwnKeyAndAWrongSignatureIsRefused'),
    signing('TestAC19AWindowHoldsAtEachLimitAndRefusesOneSecondPast'),
    callers('TestAC19UserTokenWrongSignatureAudienceExpiryRefused'),
    door('TestAC19AUserRouteAdmitsOnlyAVerifiedPersonAsItself'),
    server('TestTD01M6TWBPZVAc19UserTokenWrongSignatureAudienceExpiryRefusedAtTheEntry'),
  ),
)

void test(
  'AC-20: tokens carrying jku, x5u, an embedded jwk, alg none or HS256 are refused',
  goProof(signing('TestAC20TokensNamingTheirOwnKeyOrAForbiddenAlgorithmAreRefused')),
)

void test(
  'AC-21: an issuer listed for one entry is refused at another, and failed sign-ins are limited',
  goProof(
    callers('TestAC21TheSignInConfigReadsEachIssuerByEnvKeyAndLeavesAnUnsetOneOut'),
    callers('TestAC21ASignInConfigThatCannotBeTrustedIsRefused'),
    callers('TestAC21TheSignInFileIsReadFromDiskAndAMissingOneTrustsNoIssuer'),
    callers('TestAC21AnIssuerListedForOneEntryIsRefusedAtAnother'),
    door('TestAC21FailedSignInsFromOneAddressAreLimitedAndAnotherAddressIsNot'),
    server('TestAC21AnIssuerForOneEntryIsRefusedAtAnotherAndFailedSignInsAreLimited'),
  ),
)

void test(
  'AC-22: cached keys are not fetched again, and an unknown kid refetches once, rate limited',
  goProof(
    signing('TestAC22CachedKeysAreNotFetchedAgainAndAnUnknownKidRefetchesOnceAMinute'),
    signing('TestAC22APublishedSetReadsRSAAndP256KeysAndLeavesOthersOut'),
    guard('TestAC22TheGuardTrustsTheListedIssuersWithOneFencedKeySetEach'),
    guard('TestAC22ASignInConfigThatIsMissingOrBrokenTrustsNoIssuer'),
    guard('TestAC22ASignInFenceReachesOnlyItsOneHost'),
  ),
)

void test(
  'AC-22: a slow key set fetch does not hold up a check for a cached kid, and a check that comes meanwhile waits for that fetch',
  goProof(signing('TestAC22ASlowFetchDoesNotHoldUpACheckForAKeptKeyAndChecksShareOneFetch')),
)

void test(
  'AC-23, TD-01M6TWBPZVVWACE7A3FR5DWQ1W: input-field-cannot-name-actor, the actor is the verified person',
  goProof(
    callers('TestAC23AVerifiedPersonIsIssuerAndSubjectNeverTheEmail'),
    server('TestTD01M6TWBPZVAc23InputFieldCannotNameActor'),
    'internal/events/TestAC23ASignedInPersonAndAClientCarryingItShareOneSubjectByIssuerAndSubject',
  ),
)

void test(
  'AC-24: client-token-wrong-audience-refused with the resource metadata pointer, and a valid one runs',
  goProof(
    callers('TestAC24ClientTokenWrongAudienceRefused'),
    callers('TestAC24TheResourceMetadataNamesTheClientIssuersAndARefusalPointsAtIt'),
    door('TestAC24ATokenListsOnlyTheSignedInRoutesItVerifiesFor'),
    server('TestAC24ClientTokenWrongAudienceRefused'),
    server('TestAC24AnMCPClientIsPointedAtTheMetadataAndCallsWithItsToken'),
  ),
)

void test(
  'AC-25: a client token is never sent on to a connector or kept',
  goProof(server('TestAC25AClientTokenIsNeverSentOnToAConnectorOrKept')),
)

void test(
  'AC-26: the console sign-in refuses a missing verifier, a wrong state, nonce or redirect, and renews the session',
  goProof(
    callers('TestAC26TheConsoleIDTokenNeedsTheNonceAndTheClientAsAudience'),
    consoleSignIn('TestAC26ASignInStartsWithStateNonceAndAnS256ChallengeOnly'),
    consoleSignIn('TestAC26OnSuccessTheSessionIsRenewedWithAStrictCookie'),
    consoleSignIn('TestAC26ASignInIsRefusedForAMissingVerifierStateNonceOrRedirect'),
    consoleSignIn('TestAC26ACrossSiteRequestIsToldApartFromTheConsolesOwn'),
    consoleSignIn('TestAC26ASignInThatCannotMakeARandomValueOrReachTheIssuerIsRefused'),
    consoleSignIn('TestAC26ASessionAndAStartedSignInLapseAndAreDropped'),
    server('TestAC26ASignedInApproverAnswersAsTheMappedPersonAndACrossSiteAnswerIsRefused'),
    server('TestAC26AConsoleSessionMustMapToAnApproverAndAnswerPlainly'),
  ),
)

void test(
  'AC-27: a refused sign-in lands on a plain page that starts sign-in again',
  goProof(
    consoleSignIn('TestAC27ARefusedSignInLandsOnAPlainPageThatStartsAgainAndHoldsNoValue'),
    server('TestAC27ARefusedSignInLandsOnAPlainPageThatStartsSignInAgain'),
  ),
)

void test(
  'AC-28: only the mapped issuer plus subject holds the role',
  goProof(
    approvers('TestAC28OnlyTheMappedIssuerPlusSubjectHoldsTheRole'),
    approvers('TestAC28TheFileFindsASignedInPersonByIssuerAndSubject'),
    server('TestAC28AKeyIsNeverTakenForASignedInApprover'),
  ),
)

void test(
  'AC-28: an unmapped console session lists no approvals, outbox or runs and is told why; a mapped one sees them',
  goProof(server('TestAC28AnUnmappedConsoleSessionListsNothingAndIsToldPlainly')),
)

void test(
  'AC-29, TD-01M77BT3GQEHGDQKMHFVDBCZNC: high-risk-approval-without-reconfirmation-refused, at, before and after 5 minutes',
  goProof(
    answering('TestTD01M77BT3GQAc29TheWindowHoldsAtItsLimitAndRefusesOneSecondPast'),
    answering('TestAC29EachWayOfAnsweringAHighRiskApprovalMeetsItsCheck'),
    engine('TestTD01M77BT3GQAc29AHighRiskSignInIsTakenWithinItsWindowOnly'),
    engine('TestTD01M77BT3GQAc29AnOperatorKeyAloneIsRefusedLiveAndFakesKeepTheDevKey'),
    engine('TestAC29AnOperatorKeyKeepsAnsweringANonHighRiskApprovalLive'),
    server('TestTD01M77BT3GQAc29HighRiskApprovalWithoutReconfirmationRefused'),
  ),
)

void test(
  'AC-30: a fresh sign-in returns to the same pending card and applies no earlier click',
  goProof(
    consoleSignIn('TestAC30AFreshSignInFromACardReturnsToItSaidDone'),
    consoleSignIn('TestAC30AReturnPathToAnotherSiteIsNeverFollowed'),
    server('TestAC30AFreshSignInReturnsToTheSameCardStillPendingWithNothingApplied'),
  ),
)

void test(
  'AC-31: a failed or cancelled fresh sign-in returns to the card with the approval still open',
  goProof(consoleSignIn('TestAC31AFailedOrCancelledFreshSignInReturnsToTheCardSaidFailed')),
)

void test(
  'AC-33: Slack and Teams say a high-risk approval is answered in the console after signing in again, with a link',
  goProof(
    channels('slack/TestAC33AHighRiskSlackCardSaysToSignInAgainAndLinksTheConsole'),
    channels('teams/TestAC33AHighRiskTeamsCardSaysToSignInAgainAndLinksTheConsole'),
  ),
)

void test(
  'AC-34: two answers at once let the first win and tell the second it is already answered',
  goProof(engine('TestAC34TwoAnswersAtOnceFromTwoChannelsLetTheFirstWinAndTellTheSecond')),
)

void test(
  'AC-35, NFR-1: the record holds the verified person, the sign-in time and the channel, never a token, code, verifier or refresh token',
  goProof(
    answering('TestAC35TheAnsweredValueCarriesThePersonAndTheSignInTimeOnlyUnderASignIn'),
    engine('TestAC35TheAnswerRecordHoldsThePersonTheSignInTimeAndTheChannel'),
    server('TestAC35AndNFR1TheRecordHoldsThePersonSignInTimeAndChannelAndNoSecret'),
  ),
)
