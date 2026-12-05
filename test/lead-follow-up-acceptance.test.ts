import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { repo } from './cli-harness.js'
import {
  builtLeads,
  leadAnswers,
  plantedLeads,
  type BuiltLeads,
} from './connectors/lead-answers.js'
import { builtText, doctorOf } from './connectors/zendesk-shop.js'
import { baseWithheld, executor, proven, type TsProof } from './sign-in/proofs.js'

/** The commit this change started from, which the earlier suites are compared with. */
const base = 'f82b2b43'
const sinceBase = { skip: baseWithheld(base) }

const example = (file: string, title: string): TsProof => ({
  file: `examples/lead-follow-up/agents/tests/sales/${file}`,
  title,
})
const door = (name: string): string => `internal/door/${name}`
const signed = (name: string): string => `internal/signing/${name}`
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')

let leads: BuiltLeads

before(() => {
  leads = builtLeads()
})

after(() => {
  leads.drop()
})

void test(
  'AC-29: the README story has no refund wording and one step per acceptance',
  proven(
    [],
    [
      example('story.test.ts', 'AC-29: the README has no refund or other support desk wording'),
      example('story.test.ts', 'AC-29: the story has one numbered step per acceptance, in order'),
    ],
  ),
)

void test('AC-30: the example builds as its own project with no warning', async () => {
  assert.match(leads.printed, /follow-up: module sales, 9 steps, 0 warnings/u)
  const plan = read('examples/lead-follow-up/agents/package.json')
  assert.match(plan, /"build": "baori build"/u)
  await proven(
    [],
    [
      example(
        'plan.test.ts',
        'AC-30: the follow-up compiles to a lookup, three gates, a draft, and each write behind its own approval',
      ),
    ],
  )()
})

void test("AC-31: doctor lists every connection with its dot on an empty and a filled .env, and Acme Shop's rows are unchanged", () => {
  const grey = doctorOf(leads.root, '')
  assert.equal(grey.status, 1)
  for (const row of [
    '○ grey  anthropic (anthropic, granted): ANTHROPIC_API_KEY not set',
    '○ grey  hubspot (hubspot, granted): HUBSPOT_CLIENT_ID not set, HUBSPOT_CLIENT_SECRET not set',
    '○ grey  mail (email, granted): MAIL_PASSWORD not set, MAIL_USERNAME not set',
  ])
    assert.ok(grey.text.includes(row), row)
  const filled = Object.entries(plantedLeads).map(([key, value]) => `${key}=${value}\n`)
  const green = doctorOf(leads.root, filled.join(''))
  assert.equal(green.status, 0)
  for (const row of [
    '● green  anthropic (anthropic, granted): ready',
    '● green  hubspot (hubspot, granted): ready',
    '● green  mail (email, granted): ready',
  ])
    assert.ok(green.text.includes(row), row)
})

void test(
  "AC-31: Acme Shop's doctor suite is unchanged since the commit this change started from",
  sinceBase,
  () => {
    const changed = execFileSync(
      'git',
      ['diff', '--name-only', base, '--', 'test/doctor-acceptance.test.ts'],
      { cwd: repo, encoding: 'utf8' },
    )
    assert.equal(changed.trim(), '')
  },
)

void test('AC-32: with no key every HubSpot tool of the built example answers from the package fake', async () => {
  const answers = await leadAnswers(leads.root)
  assert.equal(answers.length, 9)
  assert.deepEqual(
    answers.map(({ tool, source }) => [tool, source]),
    answers.map(({ tool }) => [tool, 'fake']),
  )
  assert.match(JSON.stringify(answers[0]?.output), /robin\.example@example\.com/u)
})

void test('AC-19: no planted HubSpot client value or key appears in compiled output or doctor output', () => {
  const text = builtText(leads.root) + leads.printed
  const env = Object.entries(plantedLeads).map(([key, value]) => `${key}=${value}\n`)
  const doctor = doctorOf(leads.root, env.join(''))
  for (const value of Object.values(plantedLeads)) {
    assert.ok(!text.includes(value), 'a planted value reached the compiled output')
    assert.ok(!doctor.text.includes(value), 'a planted value reached the doctor output')
  }
  return proven(
    [executor('TestAC19NoClientSecretOrTokenReachesALogAnEventOrAnError')],
    [
      {
        file: 'packages/baori/test/signin-child-env.test.ts',
        title: 'AC-19: the sealed child sees none of the planted HubSpot client secret or tokens',
      },
    ],
  )()
})

void test(
  'AC-33: with no HUBSPOT_SMOKE_ env the smoke test skips and is not part of the offline npm test',
  proven(
    [],
    [
      {
        file: 'test/connector-hubspot-smoke.test.ts',
        title: 'AC-33: the HubSpot smoke skips with no HUBSPOT_SMOKE_ env, and says what to set',
      },
    ],
  ),
)

const renewal = proven([
  executor('TestAC7TheRenewalRunsOnExpiresInBeforeTheCallAndKeepsOrStoresTheRefreshToken'),
  executor('TestAC7InvalidGrantNeedsASignInAndTheFailedCallNamesTheSignInAddress'),
])
void test('AC-7: renewal on expires_in, refresh token kept, invalid_grant needs sign-in', renewal)

const lostNote = proven([executor('TestAC16ANoteWriteWhoseAnswerIsLostIsUnknownAndNotSentAgain')])
void test('AC-16: an approved note write whose answer is lost is unknown, not resent', lostNote)

const refusedNote = proven([
  executor('TestAC17ANoteHubSpotRefusesEndsWithItsReasonAndIsNotRetried'),
])
void test('AC-17: a refused approved note write ends with its reason, not retried', refusedNote)

const verified = proven([
  signed('TestAC20AVectorFromHubSpotsDocumentedSignedStringVerifies'),
  signed('TestAC20TheWindowRefusesAStaleFutureOrSecondsTimestamp'),
  signed('TestAC20AChangedMethodAddressBodyOrSignatureByteIsRefused'),
  signed('TestAC20AMissingHeaderAnEmptySecretOrTheV1AndV2HeadersAreRefused'),
  signed('TestAC20EachOfTheTwelveListedEscapesIsDecodedAndNoOther'),
])
void test('AC-20: hubspot-v3 verifies the vector and refuses each listed change', verified)

const address = proven([
  door('TestAC21TheSignedAddressIsBuiltFromThePublicAddressNeverAForgedHost'),
])
void test('AC-21: the signed address uses the public address, never a forged host', address)

const account = proven([door('TestAC23AnEventFromAnotherAccountStartsNothing')])
void test('AC-23: a verified HubSpot event from another account starts no entry', account)
