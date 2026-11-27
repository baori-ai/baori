import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync, rmSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { promisify } from 'node:util'

import { floorOf, profilePath } from './go-proofs/coverage.js'
import { executor, guard, proven, repo, signin } from './sign-in/proofs.js'

const run = promisify(execFile)
const read = (file: string): string => readFileSync(join(repo, file), 'utf8')
const scripts = (): Record<string, string> =>
  (JSON.parse(read('package.json')) as { scripts: Record<string, string> }).scripts

void test(
  'AC-8: two end users signed in on fakes each see only their own calendar events',
  proven(
    [signin('TestAC57OnFakesASignInCompletesOnTheGuardPageWithNoVendorKeyOrClientID')],
    [
      {
        file: 'examples/acme-shop/agents/tests/support/calendar.test.ts',
        title: 'AC-8: two end users signed in on fakes each read only their own calendar',
      },
      {
        file: 'test/connection-sign-in-demo.test.ts',
        title:
          'AC-8: two end users signed in on fakes run the demo through the guard and each sees only their own calendar',
      },
    ],
  ),
)

void test(
  'AC-9: the Drive TD is closed by the hosted sign-in and the guard-served Picker',
  proven(
    [signin('TestAC54AC9ThePickerPageHoldsOnlyTheAccessTokenOnceForThePersonWhoSignedIn')],
    [
      {
        file: 'packages/connector-google-drive/test/package.test.js',
        title: 'AC-9: Drive signs in through the hosted flow of the guard with its Picker',
      },
    ],
  ),
)

void test(
  'AC-12: the sealed child environment holds no token and no guard key',
  proven(
    [],
    [
      {
        file: 'packages/baori/test/signin-child-env.test.ts',
        title: 'AC-12: a step in the sealed child sees no token and no guard key',
      },
    ],
  ),
)

void test('AC-13: build and test run in every package', () => {
  assert.match(scripts().test ?? '', /--workspaces.*test:tooling.*test:go/u)
})

void test('AC-14: the new Go packages hold the coverage floor under -race, offline', async () => {
  assert.match(scripts()['test:go'] ?? '', /go test -race .*go-coverage-floor\.mjs/u)
  const profile = profilePath()
  const env = { ...process.env }
  delete env.BAORI_STORE_POSTGRES_URL
  try {
    const packages = ['./internal/signin/', './internal/store/tokens/']
    const args = ['test', '-race', '-count=1', '-covermode=atomic', `-coverprofile=${profile}`]
    await run('go', [...args, ...packages], { cwd: join(repo, 'runtime'), env, maxBuffer: 2 ** 26 })
    const { status, out } = floorOf(profile)
    assert.equal(status, 0, out)
    assert.match(out, /Every Go package of 2 covers at least/u)
  } finally {
    rmSync(dirname(profile), { recursive: true, force: true })
  }
})

void test(
  'AC-15: the rule runner is wired and the store conformance runners pass the sign-in cases',
  proven([
    'internal/store/conformance/TestAC62TheSignInSuiteRunsOnAStoreThatKeepsNothing',
    'internal/store/memory/TestAC62SignInConformanceOnTheMemoryStore',
  ]),
)

void test('AC-16: the earlier suites change only where a ruling said, each logged', () => {
  const log = read('docs/decisions-during-build.md')
  for (const ruled of [
    'test/memory-knowledge-live-acceptance.test.ts',
    'test/connector-live-smoke.test.ts',
    'packages/baori/test/connector-signin-build.test.ts',
    'packages/connector-google-drive/test/package.test.js',
  ])
    assert.ok(log.includes(ruled), `the decision log does not name ${ruled}`)
})

void test('AC-17: the comment, em dash and size checks run through npm run rules', () => {
  assert.equal(scripts().rules, 'node scripts/rules.mjs')
  assert.ok(read('docs/instructions/rules/rule-script-map.yml').length > 0)
})

void test(
  'AC-37: fewer granted scopes are refused, the page names them and nothing is stored',
  proven([signin('TestAC21ADenialIsCancelledAndAC37FewerScopesAreRefusedWithNothingStored')]),
)

void test(
  'AC-38: the authorize address holds only the declared scopes and the row records the granted set',
  proven([
    signin('TestAC19TheAuthorizeAddressCarriesAStateAndAnS256ChallengeAndOnlyTheDeclaredScopes'),
    signin('TestAC21ADenialIsCancelledAndAC37FewerScopesAreRefusedWithNothingStored'),
  ]),
)

void test(
  'AC-39: a person withdraws on their page, the row goes and the vendor revoke is called',
  proven([signin('TestAC7AC39APersonWithdrawsOnTheirPageAndTheNextCallIsRefused')]),
)

void test(
  'AC-40: the owner withdraws another person from the CLI, named by actor id',
  proven([
    signin('TestAC40AC41AC42TheOwnerWithdrawsAnyoneAndAFailedRevokeStillDeletes'),
    guard('TestAC58AC68AC40CountsHoldNamesAndNumbersTheListIsPagedAndTheOwnerWithdraws'),
  ]),
)

void test(
  "AC-41: person A cannot withdraw B's sign-in",
  proven([signin('TestAC40AC41AC42TheOwnerWithdrawsAnyoneAndAFailedRevokeStillDeletes')]),
)

void test(
  'AC-42: a failed or missing vendor revoke still deletes the row and says so',
  proven([signin('TestAC40AC41AC42TheOwnerWithdrawsAnyoneAndAFailedRevokeStillDeletes')]),
)

void test(
  'AC-43: removing a connection or erasing a tenant withdraws every sign-in on it',
  proven([
    signin('TestAC43RemovingAConnectionOrErasingATenantWithdrawsEverySignIn'),
    signin('TestAC43RemovingAConnectionFromTheTableWithdrawsItsSignInsAtStart'),
  ]),
)

void test(
  'AC-44: sign-in, refresh failure and withdrawal events name who, whose and when, no token',
  proven([
    signin('TestAC43RemovingAConnectionOrErasingATenantWithdrawsEverySignIn'),
    signin('TestAC11NoFixtureValueReachesTheStoreAnEventALogASentenceOrAPage'),
  ]),
)

void test(
  'AC-45: an echoed code or refresh token reaches no event, log or sentence, only an error code',
  proven([signin('TestAC63AC45VendorEdgesAreReducedToACodeOrAFenceSentence')]),
)

void test(
  'AC-46: the pages are no-store, refuse framing, are rate limited and echo no vendor value',
  proven([
    signin('TestAC46ThePagesAreRateLimitedPerTenantAndSource'),
    'internal/server/TestAC46TheSignInPagesAreMountedOutsideTheFrontDoorAndTakeTheirOwnForms',
  ]),
)

void test(
  'AC-47: the guard pages are plain server-rendered pages with labelled buttons and visible focus',
  proven([
    signin('TestAC36TheStartPageNamesTheConnectionTheToolAndWhatBaoriMayReadBeforeTheVendor'),
  ]),
)

void test(
  'AC-71: a 401 on a call not safe to replay is renewed but not sent again',
  proven([executor('TestAC71AWriteRefusedWithA401IsRenewedButNotSentAgain')]),
)
