import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { executor, guard, proven, repo, signin } from './sign-in/proofs.js'

const connect = 'packages/baori/test/connect-command.test.ts'
const drive = 'packages/connector-google-drive/test/package.test.js'
const doctor = {
  file: connect,
  title: 'AC-48, AC-49, AC-68: doctor shows each sign-in on one line, a count for end users',
}
const states = signin('TestAC48AC49DoctorStatesFlagASignInMadeUnderAnotherRedirectAddress')
const kept = guard('TestAC55AC48TheOwnerKeepsATokenAndDoctorReadsEachConnectionsState')
const counts = guard('TestAC58AC68AC40CountsHoldNamesAndNumbersTheListIsPagedAndTheOwnerWithdraws')
const rejected = signin('TestAC5ARejectedRefreshMarksTheRowAndTheNextCallIsRefusedWithTheAddress')
const tenants = signin('TestAC31AC32ATokenIsReadForTheRunsTenantAndActorOnlyWithNoFallback')
const refused = executor('TestAC10ARefusedSignInStopsTheCallNamingTheConnectionAndNoSecret')
const withdrawn = signin('TestAC7AC39APersonWithdrawsOnTheirPageAndTheNextCallIsRefused')
const memory = 'internal/store/memory/TestAC62SignInConformanceOnTheMemoryStore'
const keys = {
  file: drive,
  title: 'AC-53, AC-69: the package names the client keys only, no refresh token',
}

void test(
  'AC-48: doctor shows each connection signed in, expiring with when, or needing sign-in',
  proven([kept, states], [doctor]),
)

void test('AC-49: doctor flags a moved redirect address', proven([states], [doctor]))

void test(
  'AC-50: baori connect prints the sign-in address first, waits and prints the outcome',
  proven(
    [
      guard('TestAC7AC50TheOwnersCommandsReachTheRunningGuardThatHoldsTheStore'),
      signin('TestAC7AC50TheOwnersSignInRoutesAnswerAnOperatorAndNeverCarryAToken'),
      'internal/server/TestAC7TheOwnersSignInRoutesSitBehindTheKeyAndNameAnOperatorAsFull',
    ],
    [
      { file: connect, title: 'AC-50: baori connect prints the sign-in address first, waits' },
      {
        file: connect,
        title: 'AC-7, AC-50: connect hands a running guard address and operator key',
      },
      {
        file: 'test/connection-sign-in-demo.test.ts',
        title: 'AC-7: the owner withdraws a sign-in through the running guard that holds the store',
      },
    ],
  ),
)

void test('AC-51: the refusal names the connection and the full sign-in address, from the catalog', () => {
  const catalog = readFileSync(join(repo, 'docs/modules/guard/error-catalog.md'), 'utf8')
  assert.match(catalog, /to sign in before it can be used: open <address>/u)
  return proven([tenants, refused])()
})

void test(
  'AC-52: signing in through the address in the sentence lets the next run succeed',
  proven([rejected]),
)

void test(
  'AC-53: the Drive source uses the stored token and ignores any refresh token in the env',
  proven([executor('TestAC53TheGuardSignsAPersonsCallWithTheTokenItAloneHoldsAndHidesIt')], [keys]),
)

void test(
  'AC-54: the Picker page holds only the short-lived access token, for the person alone',
  proven([
    signin('TestAC54AC9ThePickerPageHoldsOnlyTheAccessTokenOnceForThePersonWhoSignedIn'),
    signin('TestAC54NoPickerIsOfferedWhereNoneIsDeclaredAndAWithdrawnSignInGetsNoPage'),
  ]),
)

void test(
  'AC-55: a refreshToken setting is refused and the ruled live tests keep a sealed token',
  proven(
    [kept],
    [
      {
        file: 'packages/baori/test/connector-signin-build.test.ts',
        title: 'AC-55: a refreshToken setting is refused with a sentence naming baori connect',
      },
    ],
  ),
)

void test(
  'AC-56: the real vendor smoke is proven skipped and the run stays offline',
  proven(
    [],
    [
      {
        file: 'test/connection-sign-in-smoke.test.ts',
        title: 'AC-56: the real calendar smoke is skipped with its env absent',
      },
    ],
  ),
)

void test(
  'AC-57: on fakes sign-in completes on the guard page and the worker gets the person, no token',
  proven(
    [
      signin('TestAC57OnFakesASignInCompletesOnTheGuardPageWithNoVendorKeyOrClientID'),
      guard('TestAC57AFakesGuardHostsSignInWithNoKeySet'),
      'internal/engine/TestAC57TheExecuteRequestCarriesTheRunPersonAndNoToken',
    ],
    [
      {
        file: 'packages/baori/test/fakes-signin.test.ts',
        title: 'AC-57: on fakes a per-person fake is given the run person and never a token',
      },
    ],
  ),
)

void test('AC-58: the Egret summary holds connection names and counts only', proven([counts]))

void test(
  'AC-59: a second sign-in keeps one row, under the fixed installation actor when not per person',
  proven([signin('TestAC59AnInstallationSignInIsOneRowUnderTheFixedActor')]),
)

void test('AC-60: a rejected refresh sets needs sign-in in the same write', proven([rejected]))

void test(
  'AC-61: the verifier is sealed, a pending take is one write and expired rows are purged',
  proven(['internal/store/tokens/TestAC61AStoreThatFailsGivesAnErrorAndNeverAToken', memory]),
)

void test(
  'AC-62: the memory, embedded and Postgres stores pass the token custody cases',
  proven([
    memory,
    'internal/store/embedded/TestAC62SignInConformanceOnTheEmbeddedStore',
    'internal/store/postgres/TestAC62SignInConformanceOnPostgres',
    'internal/store/tokens/TestAC62TheSignInSuiteRunsOnTheSharedStatements',
  ]),
)

void test(
  'AC-63: a token or revoke address off the allowed hosts is refused by the fence',
  proven([
    signin('TestAC63ATokenAddressOffTheHostsIsRefusedByTheFence'),
    signin('TestAC63AC45VendorEdgesAreReducedToACodeOrAFenceSentence'),
  ]),
)

void test(
  'AC-64: the TS block, connections.json and the Go sign-in agree',
  proven(
    ['internal/connections/TestAc64TheGoSignInAgreesWithTheContractOnRevokeQueryExpiryAndEndUser'],
    [
      {
        file: 'packages/contract/test/signin.test.ts',
        title: 'AC-64: a package declares authorize, token, scopes, revoke, query, expiry',
      },
    ],
  ),
)

void test(
  'AC-65: no expires_in uses the declared expiry and a query declaration sends the token there',
  proven([
    signin('TestAC65NoExpiresInUsesTheDeclaredExpiry'),
    executor('TestAC35AC65TheRunsActorChoosesTheTokenAndAQueryDeclarationSendsItThere'),
  ]),
)

void test('AC-66: a withdrawal leaves no soft-deleted copy', proven([withdrawn]))

void test('AC-67: the sign-in page covers the flow, custody, fakes and what Egret sees', () => {
  const page = readFileSync(join(repo, 'docs/instructions/connectors/sign-in.md'), 'utf8')
  for (const part of ['redirect address', 'refresh', 'end user', 'Withdraw', 'fakes', 'Egret'])
    assert.ok(page.includes(part), `the sign-in page says nothing of ${part}`)
})

void test(
  'AC-68: the list is paged and doctor shows a count, never names',
  proven([counts], [doctor]),
)

void test('AC-69: the Drive package and its env example hold no refresh token', proven([], [keys]))

void test(
  'AC-70: a slow code exchange times out after exactly one attempt',
  proven([signin('TestAC24AC70ASlowCodeExchangeFailsOnceWithNoRetryAndNothingStored')]),
)

void test(
  'AC-72: the sign-in address in a refused sentence carries no vendor value, state or secret',
  proven([tenants, refused]),
)
