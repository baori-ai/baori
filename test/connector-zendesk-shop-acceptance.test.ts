import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { repo, triageCopy } from './cli-harness.js'
import {
  builtShop,
  builtText,
  doctorOf,
  planted,
  playAnswers,
  type BuiltShop,
} from './connectors/zendesk-shop.js'
import { baseWithheld, executor, proven, signin, type TsProof } from './sign-in/proofs.js'

const base = 'ac3042e2'
const sinceBase = { skip: baseWithheld(base) }

const engine = (name: string): string => `internal/engine/${name}`
const signing = (name: string): string => `internal/signing/${name}`
const server = (name: string): string => `internal/server/${name}`
const build = (title: string): TsProof => ({
  file: 'packages/baori/test/connector-site-build.test.ts',
  title,
})
const writeWaits = engine(
  'TestAC19AC20AC22ACommentWithNoFlagIsBoundAndSentAsAnInternalNoteOnceAfterTheApproval',
)
const rotates = executor(
  'TestAC9AC31ARefreshRotatesAndNoTokenSecretCodeOrStateReachesALogAnEventOrAnError',
)

const leakProofs = proven(
  [
    rotates,
    writeWaits,
    signin('TestAC8AnInvalidScopeLeavesItNotSignedInWithARetryAndTheEarlierSignInUntouched'),
  ],
  [
    {
      file: 'packages/baori/test/signin-child-env.test.ts',
      title:
        'AC-31: the sealed child sees none of the planted Zendesk client secret, tokens or webhook secret',
    },
  ],
)
const approvalProof = proven(
  [writeWaits],
  [
    {
      file: 'test/connector-zendesk-play.test.ts',
      title:
        'AC-33: in Play with no key the fake add-comment runs behind its approval and answers only after approving',
    },
  ],
)

let shop: BuiltShop

before(() => {
  shop = builtShop(triageCopy)
})

after(() => {
  shop.drop()
})

const plantedValues = Object.values(planted)

void test(
  'AC-23: with no statuses setting the status enum is new, open, pending, hold, solved; a set narrows it and refuses solved before any request',
  proven(
    [executor('TestAC23AStatusOutsideTheConnectionsSetIsRefusedBeforeAnyRequest')],
    [
      build('AC-23: with no statuses setting the status enum is the default list'),
      build('AC-23: a statuses setting narrows the status enum to exactly those values'),
    ],
  ),
)

void test(
  'AC-24: an empty statuses setting or a value outside the six states fails the build naming the connection and the value',
  proven(
    [],
    [build('AC-24: an empty statuses list or a value outside the far side states fails the build')],
  ),
)

void test(
  'AC-25: update-status on a closed ticket gives a clear catalogued error',
  proven([executor('TestAC25UpdatingAClosedTicketGivesAClearErrorWithNoVendorBody')]),
)

void test(
  'AC-26: a write whose response times out is not retried automatically',
  proven([executor('TestAC26AWriteWhoseAnswerIsLostIsNotSentAgain')]),
)

void test(
  'AC-27: scripted 429s wait as told on an injected clock, stop after the bounded retries, and the per-ticket limit is a clear error',
  proven([executor('TestAC27A429WaitsAsToldAndStopsAfterTheBoundedRetriesWithAClearError')]),
)

void test(
  'AC-28: a redirect or a next_page link naming another host is refused by the fence',
  proven([executor('TestAC28ARedirectOrANextPageLinkToAnotherHostIsNeverFollowed')]),
)

void test(
  'AC-29: a valid Zendesk signature is accepted, and a tampered, wrongly keyed, unsigned, unstamped, rewritten or stale delivery is refused before any entry starts',
  proven([
    signing('TestAC29AZendeskDeliveryWithNoTimestampOrAReserialisedBodyIsRefused'),
    signing('TestAC2RecordedStripeSlackAndZendeskFixturesVerifyAtTheirPinnedClock'),
    signing('TestAC3ATamperedBodyAStaleTimestampOrTheWrongSecretIsRefused'),
    signing('TestAC4AMissingOrMalformedSignatureHeaderOrAnUnknownSchemeIsRefused'),
    signing('TestAC5TheWindowAcceptsExactlyFiveMinutesAndRefusesOneSecondMoreEitherWay'),
    server('TestAC3AC31ARefusedDeliveryStartsNothingWritesNoEventAndLogsOnlyItsReason'),
    server('TestAC4AMissingSignatureHeaderIsRefusedWithTheOneSentence'),
  ]),
)

void test(
  'AC-30: the same delivery id twice starts only one entry run',
  proven([server('TestAC9ASignedDeliveryRetriedAnswersTheSameRunMarkedReplayed')]),
)

void test('AC-31: no planted token or secret appears in compiled output, events, errors or doctor output', async () => {
  const text = builtText(shop.root) + shop.printed
  const env = Object.entries(planted).map(([key, value]) => `${key}=${value}\n`)
  const doctor = doctorOf(shop.root, env.join(''))
  for (const value of plantedValues) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached the doctor output')
  }
  await leakProofs()
})

void test(
  'AC-32: requester email and name and comment bodies carry the personal data class',
  proven(
    [executor('TestAC13GetTicketReturnsTheTicketWithItsDeclaredDataClassesOnTheAccountsHost')],
    [
      {
        file: 'packages/connector-zendesk/test/package.test.js',
        title: 'AC-32: requester email and name, comment bodies and ticket text are personal',
      },
    ],
  ),
)

void test('AC-33: in Play with no key every Zendesk tool answers from the fake, and a comment lands only after the bound approval', async () => {
  const answers = await playAnswers(shop.root)
  assert.deepEqual(
    answers.map(({ tool, source }) => [tool, source]),
    answers.map(({ tool }) => [tool, 'fake']),
  )
  assert.match(JSON.stringify(answers[0]?.output), /Order arrived damaged/u)
  await approvalProof()
})

void test('AC-34: doctor lists zendesk and zendesk-tickets with their dots, the client keys grey when unset and green when set', () => {
  const grey = doctorOf(shop.root, '')
  assert.match(grey.text, /○ grey {2}zendesk \(webhook, granted\): ZENDESK_WEBHOOK_SECRET not set/u)
  assert.match(
    grey.text,
    /○ grey {2}zendesk-tickets \(zendesk, granted\): ZENDESK_CLIENT_ID not set, ZENDESK_CLIENT_SECRET not set/u,
  )
  const green = doctorOf(shop.root, 'ZENDESK_CLIENT_ID=x\nZENDESK_CLIENT_SECRET=y\n')
  assert.match(green.text, /● green {2}zendesk-tickets \(zendesk, granted\): ready/u)
})

void test(
  'AC-35: a lapsed or withdrawn sign-in names the sign-in address in doctor and in every call, with no raw vendor error',
  proven(
    [
      executor('TestAC35ALapsedSignInNamesTheSignInAddressAndNoRawVendorError'),
      signin('TestAC11AC35DoctorStatesShowALapsedOrWithdrawnZendeskSignInWithItsSignInAddress'),
    ],
    [
      {
        file: 'packages/baori/test/connect-command.test.ts',
        title:
          'AC-48, AC-49, AC-68: doctor shows each sign-in on one line, a count for end users and a moved redirect',
      },
    ],
  ),
)

void test('AC-36: triage compiles with no warning holding zendesk-tickets:read', () => {
  assert.match(shop.printed, /triage: module support, \d+ steps, 0 warnings/u)
  const plan = readFileSync(join(shop.root, '.baori/plans/triage.json'), 'utf8')
  assert.match(plan, /"connections":\s*\[[^\]]*"zendesk-tickets:read"/u)
})

void test(
  'AC-36: .env.example gains only the two client keys since this change started',
  sinceBase,
  () => {
    const keysOf = (text: string): string[] =>
      text.split('\n').filter((line) => /^[A-Z_]+=/u.test(line))
    const before = execFileSync('git', ['show', `${base}:examples/acme-shop/.env.example`], {
      cwd: repo,
      encoding: 'utf8',
    })
    const now = readFileSync(join(repo, 'examples/acme-shop/agents/.env.example'), 'utf8')
    const gained = keysOf(now).filter((key) => !keysOf(before).includes(key))
    assert.deepEqual(gained, ['ZENDESK_CLIENT_ID=', 'ZENDESK_CLIENT_SECRET='])
  },
)

void test(
  'AC-37: the Zendesk smoke is skipped offline and says what to set',
  proven(
    [],
    [
      {
        file: 'test/connector-zendesk-smoke.test.ts',
        title: 'AC-37: the Zendesk smoke is skipped with its env absent, and says what to set',
      },
    ],
  ),
)

void test('AC-38: a Connectors module owns every connector package, with a summary and a Zendesk page naming tools, scopes, sign-in, webhook and sourced vendor facts', () => {
  const map = readFileSync(join(repo, 'docs/instructions/rules/module-map.yml'), 'utf8')
  const module = map.slice(map.indexOf('  - name: Connectors\n'))
  assert.match(module, /^ {2}- name: Connectors\n {4}slug: connectors\n/u)
  const packages = readdirSync(join(repo, 'packages')).filter((name) =>
    name.startsWith('connector-'),
  )
  for (const name of packages) {
    assert.match(module, new RegExp(`- packages/${name}\\n`, 'u'), name)
    assert.ok(!map.slice(0, map.indexOf(module)).includes(`- packages/${name}\n`), name)
  }
  const docs = join(repo, 'docs/modules/connectors')
  assert.ok(existsSync(join(docs, 'index/summary.md')))
  const page = ['business', 'technical', 'api']
    .map((name) => readFileSync(join(docs, `features/zendesk/${name}.md`), 'utf8'))
    .join('\n')
  for (const named of [
    'get-ticket',
    'list-ticket-comments',
    'search-tickets',
    'add-comment',
    'update-status',
    'tickets:read',
    'tickets:write',
    '`read`',
    'Sign-in',
    'hmac-sha256',
    'Vendor facts',
    'https://developer.zendesk.com/',
  ])
    assert.ok(page.includes(named), named)
})

void test(
  'AC-39: signin/ and connector/ hold no more Go source files than before this change',
  sinceBase,
  () => {
    for (const folder of ['runtime/internal/signin', 'runtime/internal/connector']) {
      const sources = (names: string[]): string[] =>
        names.filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'))
      const listed = execFileSync('git', ['ls-tree', '--name-only', `${base}:${folder}`], {
        cwd: repo,
        encoding: 'utf8',
      })
      const now = sources(readdirSync(join(repo, folder)))
      assert.ok(now.length <= sources(listed.split('\n')).length, folder)
    }
  },
)
