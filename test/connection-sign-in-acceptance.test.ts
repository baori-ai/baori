import { test } from 'node:test'

import { executor, fixture, guard, proven, signin } from './sign-in/proofs.js'

const flow = signin(
  'TestAC19TheAuthorizeAddressCarriesAStateAndAnS256ChallengeAndOnlyTheDeclaredScopes',
)
const denied = signin('TestAC21ADenialIsCancelledAndAC37FewerScopesAreRefusedWithNothingStored')
const replayed = signin('TestAC2AC22AReplayedStateShowsDoneAndLeavesTheTokenUnchanged')
const links = signin('TestAC33ALinkStartsOneSignInOnlyAndAC23TwoTabsCompleteOnce')
const startPage = signin(
  'TestAC36TheStartPageNamesTheConnectionTheToolAndWhatBaoriMayReadBeforeTheVendor',
)
const rejected = signin('TestAC5ARejectedRefreshMarksTheRowAndTheNextCallIsRefusedWithTheAddress')
const tenants = signin('TestAC31AC32ATokenIsReadForTheRunsTenantAndActorOnlyWithNoFallback')
const slowExchange = signin('TestAC24AC70ASlowCodeExchangeFailsOnceWithNoRetryAndNothingStored')

void test(
  'AC-1: a redirect with a wrong state is refused and nothing is stored',
  proven([signin('TestAC1AWrongStateIsRefusedAndNothingIsStored')]),
)

void test('AC-2: a replayed state is refused and the stored token is unchanged', proven([replayed]))

void test(
  'AC-3: a replayed code is refused and the fixture records no second exchange',
  proven([
    signin('TestAC3AReplayedCodeIsRefusedByTheVendorAndNothingNewIsStored'),
    fixture('TestAC3TheFixtureExchangesACodeOnceWithItsVerifierAndRefusesAReplay'),
  ]),
)

void test(
  'AC-4: two concurrent runs on an expired token refresh exactly once and both use the new token',
  proven([signin('TestAC4TwoConcurrentRunsRefreshOnceAndBothUseTheNewToken')]),
)

void test(
  'AC-5: an invalid_grant refresh marks the connection as needing sign-in and the next call is refused',
  proven([
    rejected,
    fixture('TestAC5TheFixtureRefreshesRotatesRejectsAndRecordsTheAccountOfEachCall'),
  ]),
)

void test(
  'AC-6: actor A calling with an input naming B uses A token only',
  proven([signin('TestAC6ActorANeverUsesBsTokenEvenWhenAnInputNamesB')]),
)

void test(
  'AC-7: after a withdrawal the next call is refused with the sentence and the sign-in address',
  proven([signin('TestAC7AC39APersonWithdrawsOnTheirPageAndTheNextCallIsRefused')]),
)

void test(
  'AC-10: no access token, refresh token or verifier appears in clear in the raw store rows',
  proven([
    signin('TestAC10NoTokenOrVerifierIsKeptInClearInTheStoreFile'),
    'internal/memory/TestAc10TheSignInKeyHasItsOwnLabelAndNeverEqualsAnotherKey',
  ]),
)

void test(
  'AC-11: no canary value reaches the store bytes, events, logs, sentences, stories or compiled output',
  proven([signin('TestAC11NoFixtureValueReachesTheStoreAnEventALogASentenceOrAPage')]),
)

void test(
  'AC-18: an expired pending sign-in, a foreign state, a missing verifier or another actor is refused',
  proven([signin('TestAC18AnExpiredPendingSignInAnExpiredLinkAndABrokenVerifierAreRefused')]),
)

void test(
  'AC-19: the authorize address carries a single-use state and an S256 challenge, never plain',
  proven([flow, fixture('TestAC19TheFixtureRefusesAWrongVerifierAndSendsADenialBack')]),
)

void test(
  'AC-20: the redirect address comes only from the configured public address',
  proven([guard('TestAC20TheGuardHostsSignInLiveWithItsKeyAndADurableStoreOnly'), startPage, flow]),
)

void test(
  'AC-21: a denied consent or a reused state says sign-in did not complete and keeps the earlier one',
  proven([denied, replayed]),
)

void test('AC-22: a reload of a completed sign-in shows already signed in', proven([replayed]))

void test(
  'AC-23: of two tabs only one completes, and an expired pending sign-in keeps the earlier state',
  proven([
    links,
    signin('TestAC23TheRedirectPageNamesEachOutcomeAndNeverEchoesAVendorValue'),
    signin('TestAC23EveryOutcomeHasPlainWords'),
  ]),
)

void test(
  'AC-24: a token answer past the fence timeout stores nothing, releases the lock and is not retried',
  proven([
    slowExchange,
    signin('TestAC24ASignInTheStoreCannotKeepIsRefusedAndNothingIsStored'),
    fixture('TestAC24TheFixtureHoldsASlowAnswerUntilTheCallerGivesUp'),
  ]),
)

void test(
  'AC-25: a refresh happens only inside the margin on the injected clock',
  proven([signin('TestAC25ATokenIsRenewedOnlyInsideTheMargin')]),
)

void test(
  'AC-26: a 401 after the one refresh is refused with the sign-in sentence and no loop',
  proven([
    executor('TestAC26AReadRefusedTwiceAfterItsOneRenewalEndsWithTheSignInSentence'),
    executor('TestAC26AToolReadIsReplayedOnceAndASecond401GivesTheSignInSentence'),
    executor('TestAC26ASourceReadSignedInTheQueryIsRenewedOnceAndARefusedRenewalStops'),
    signin('TestAC26ARenewAfterA401IsOnceAndATokenAlreadyRenewedIsReused'),
  ]),
)

void test(
  'AC-27: a token address that is down refuses the call at once and the connection stays signed in',
  proven([
    signin('TestAC27AVendorDownDuringARefreshRefusesAtOnceAndStaysSignedIn'),
    fixture('TestAC27TheFixtureIsDownSlowHeldOrRefusesAClientAndRecordsRevokes'),
  ]),
)

void test(
  'AC-28: a rotated refresh token replaces the old one in the same sealed write',
  proven([signin('TestAC28ARotatedRefreshTokenReplacesTheOldOneInTheSameWrite')]),
)

void test(
  'AC-29: two guard handles on one store refresh once and the waiter reuses the token',
  proven([signin('TestAC29TwoGuardsOnOneStoreRefreshOnceAndTheWaiterReusesTheWinnersToken')]),
)

void test(
  'AC-30: a lock whose holder died is taken over after its lease and refreshed once',
  proven([signin('TestAC30ALockWhoseHolderDiedIsTakenOverAfterItsLease')]),
)

void test('AC-31: a run in another tenant never reads the token of the first', proven([tenants]))

void test(
  'AC-32: A is refused with the sentence and never falls back to B or an installation token',
  proven([tenants, 'internal/signin/TestAC6ActorANeverUsesBsTokenEvenWhenAnInputNamesB']),
)

void test('AC-33: a personal link starts one sign-in only, within its life', proven([links]))

void test(
  'AC-34: a link minted for A stores the token under A whatever the page or query names',
  proven([signin('TestAC34TheActorComesFromTheLinkNeverFromTheQuery')]),
)

void test(
  'AC-35: the token lookup takes the tenant and actor from the trusted run context',
  proven([executor('TestAC35AC65TheRunsActorChoosesTheTokenAndAQueryDeclarationSendsItThere')]),
)

void test(
  'AC-36: the start page names the connection, the tool and what Baori may read',
  proven([startPage]),
)
