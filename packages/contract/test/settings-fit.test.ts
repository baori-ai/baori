// @obligation AC-11 AC-12 AC-13 AC-19 AC-32 AC-33 AC-34 AC-39 AC-42
import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { codeSettingsOf, type CodeSettingsResult } from '../src/settings/code-settings.js'
import { declarationOf } from '../src/settings/declarations.js'
import { checkCodeSettings } from '../src/settings/documents.js'
import { fitOf, type Fit, type FitRefusal } from '../src/settings/fit.js'
import { digestOf, signEnvelope, verifyEnvelope } from '../src/signing/dsse.js'
import type { PayloadType } from '../src/signing/types.js'
import type { CodeSettings, ConfigVersion, SettingKey, SettingValue } from '../src/types.js'

type Node = Record<string, unknown>
const json = (path: string): unknown =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8'))

const RELEASE: PayloadType = 'application/vnd.baori.release.v1+json'
const DESIRED: PayloadType = 'application/vnd.baori.c9.desired-state.v1+json'
const scheme = 'ecdsa-p256-sha256'
const { privateKey, publicKey } = generateKeyPairSync('ec', { namedCurve: 'P-256' })
const publicKeyPem = publicKey.export({ format: 'pem', type: 'spki' })
const keys = [{ keyid: 'release-test', scheme, publicKeyPem } as const]

/** Signs a payload and verifies it under a payload type, as a consumer of a signed release does. */
function verified(payload: unknown, signedAs = RELEASE, readAs = signedAs) {
  const bytes = Buffer.from(JSON.stringify(payload))
  const envelope = signEnvelope(signedAs, bytes, { keyid: 'release-test', scheme, privateKey })
  return verifyEnvelope(JSON.stringify(envelope), { payloadType: readAs, keys })
}

/** The existing first-release pass fixture, its refund agent changed by patch. */
function releaseWith(patch: Node = {}): Node {
  const release = json('conformance/release/pass/first-release.json') as Node
  const [agent] = (release.projection as { agents: Node[] }).agents
  return { ...release, projection: { agents: [{ ...agent, ...patch }] } }
}

/** The code version settings of the refund agent, from the fixture changed by patch and then signed. */
async function codeOf(patch: Node = {}): Promise<CodeSettings> {
  const result = codeSettingsOf(await verified(releaseWith(patch)), 'refund')
  assert.ok(result.ok, JSON.stringify(result))
  return result.value
}

function refusalOf(result: CodeSettingsResult): { code: string; sentence: string } {
  if (result.ok) return assert.fail('codeSettingsOf refuses')
  return result
}

const valueOf = (settings: SettingValue[], key: SettingKey, target?: string) =>
  settings.find((one) => one.key === key && one.target === target)?.value
const eur = (amount_minor: number, currency = 'EUR') => ({ amount_minor, currency })

/** A value written with the type its declaration names. */
function v(key: string, value: SettingValue['value'], target?: string): SettingValue {
  const type = declarationOf(key)?.type ?? 'integer'
  const one = { key, type, value } as SettingValue
  return target === undefined ? one : { ...one, target }
}

/** A config version for the refund agent holding the given values. */
function configOf(values: SettingValue[], extra: Partial<ConfigVersion> = {}): ConfigVersion {
  const base = json('examples/config-version/first-version.json') as ConfigVersion
  return { ...base, values, ...extra }
}

const codes = (fit: Fit): string[] => (fit.ok ? [] : fit.refusals.map((one) => one.code))
function only(fit: Fit): FitRefusal {
  if (fit.ok) return assert.fail('the config version does not fit')
  const [first, ...more] = fit.refusals
  assert.ok(first && more.length === 0, JSON.stringify(fit.refusals))
  return first
}

void test('AC-11 AC-33: hosts, budgets, approvals, pause and runs per day come from the first-release fixture', async () => {
  const signed = await verified(releaseWith())
  const result = codeSettingsOf(signed, 'refund')
  assert.ok(result.ok && signed.ok, JSON.stringify(result))
  const code = result.value
  assert.deepEqual([code.agent, code.candidates.hosts], ['refund', ['api.shopify.com']])
  assert.equal(code.code_version, digestOf(signed.bytes))
  assert.equal(valueOf(code.settings, 'host.on', 'api.shopify.com'), true)
  assert.deepEqual(valueOf(code.settings, 'budget.run.money'), eur(5))
  assert.equal(valueOf(code.settings, 'approval.count', 'issue_refund'), 1)
  assert.deepEqual(valueOf(code.settings, 'approval.roles', 'issue_refund'), ['approver'])
  assert.equal(valueOf(code.settings, 'approval.channel', 'issue_refund'), 'email')
  assert.equal(valueOf(code.settings, 'pause'), false)
  assert.equal(valueOf(code.settings, 'runs.max_per_day'), 10000000)
  assert.equal(checkCodeSettings(code).ok, true)
})

void test('AC-11: a monthly budget, a required count and two approver roles are carried over', async () => {
  const code = await codeOf({
    budget: { per_run: eur(5), per_month: eur(900) },
    approvals: [
      { step: 'issue_refund', who: 'approver', channel: 'email', required_count: 2 },
      { step: 'issue_refund', who: 'finance-lead', channel: 'email' },
      { step: 'issue_refund', who: 'approver', channel: 'email' },
    ],
  })
  assert.deepEqual(valueOf(code.settings, 'budget.month.money'), eur(900))
  assert.equal(valueOf(code.settings, 'approval.count', 'issue_refund'), 2)
  const roles = valueOf(code.settings, 'approval.roles', 'issue_refund')
  assert.deepEqual(roles, ['approver', 'finance-lead'])
})

void test('AC-32: an unsigned agent.json, a raw release or a hand-made result is refused', () => {
  const agentJson = { risk: 'low', budget: { run: { money: { amount: 5, currency: 'EUR' } } } }
  for (const raw of [agentJson, releaseWith(), { ok: true, payload: releaseWith() }, null, 'x']) {
    const refusal = refusalOf(codeSettingsOf(raw, 'refund'))
    assert.equal(refusal.code, 'release-not-verified')
    assert.match(refusal.sentence, /verify the release envelope with verifyEnvelope/)
  }
})

void test('AC-32: a verifier refusal is refused as an unverified release', async () => {
  const wrongType = await verified(releaseWith(), RELEASE, DESIRED)
  assert.equal(refusalOf(codeSettingsOf(wrongType, 'refund')).code, 'release-not-verified')
})

void test('AC-32: a verified result whose payload was changed after verifying is refused', async () => {
  const signed = await verified(releaseWith())
  const changed = { ...signed, payload: { ...releaseWith(), sequence: 2 } }
  assert.equal(refusalOf(codeSettingsOf(changed, 'refund')).code, 'release-bytes-differ')
  const broken = { ok: true, payload: {}, bytes: new Uint8Array([0xff]), keyid: 'k' }
  assert.equal(refusalOf(codeSettingsOf(broken, 'refund')).code, 'release-bytes-differ')
})

void test('AC-32: verified bytes that are not a release are refused', async () => {
  const other = await verified({ environment: 'production' }, DESIRED)
  const refusal = refusalOf(codeSettingsOf(other, 'refund'))
  assert.equal(refusal.code, 'not-a-release')
  assert.match(refusal.sentence, /verify a release envelope/)
})

void test('AC-32: an agent the release does not hold is refused, naming it', async () => {
  const refusal = refusalOf(codeSettingsOf(await verified(releaseWith()), 'billing'))
  assert.equal(refusal.code, 'agent-not-in-release')
  assert.match(refusal.sentence, /no agent billing/)
})

void test('AC-32: a release whose approval channel is not a driver name gives a refusal', async () => {
  const approvals = [{ step: 'issue_refund', who: 'approver', channel: 'Email Box' }]
  const refusal = refusalOf(codeSettingsOf(await verified(releaseWith({ approvals })), 'refund'))
  assert.equal(refusal.code, 'code-settings-refused')
  assert.match(refusal.sentence, /fix the release/)
})

void test('AC-12: declared values in type and bounds with a declared candidate host on fit', async () => {
  const values = [
    v('host.on', true, 'api.shopify.com'),
    v('budget.run.money', eur(20)),
    v('approval.count', 2, 'issue_refund'),
    v('approval.roles', ['approver', 'finance-lead'], 'issue_refund'),
    v('pause', true),
    v('runs.max_per_day', 500),
  ]
  const fit = fitOf(await codeOf(), configOf(values))
  assert.ok(fit.ok, JSON.stringify(fit))
  assert.deepEqual(valueOf(fit.values, 'budget.run.money'), eur(20))
  assert.equal(valueOf(fit.values, 'approval.channel', 'issue_refund'), 'email')
  assert.equal(valueOf(fit.values, 'runs.max_per_day'), 500)
})

void test('AC-12: a config version made for another code version still fits', async () => {
  const code = await codeOf()
  const madeFor = `sha256:${'a'.repeat(64)}`
  const config = configOf([v('budget.run.money', eur(7))], { made_for: madeFor })
  assert.notEqual(config.made_for, code.code_version)
  assert.equal(fitOf(code, config).ok, true)
})

void test('AC-12: an empty config version fits and every value is the starting value', async () => {
  const code = await codeOf()
  const fit = fitOf(code, configOf([]))
  assert.ok(fit.ok)
  assert.deepEqual(fit.values, code.settings)
})

void test('AC-12: a rollback to older values runs the same fit check and fits', async () => {
  const code = await codeOf()
  const older = configOf([v('budget.run.money', eur(3))])
  const rollback = configOf(older.values, { sequence: 3, previous: `sha256:${'b'.repeat(64)}` })
  assert.deepEqual(fitOf(code, rollback), fitOf(code, older))
  assert.equal(fitOf(code, rollback).ok, true)
})

/** Refusals of one value: what is wrong, the values, the stable code and the sentence it says. */
const refusals: [string, ConfigVersion, string, RegExp][] = [
  [
    'an undeclared setting',
    configOf([v('budget.day', 1)]),
    'undeclared-setting',
    /budget\.day is not a declared setting; set only a setting of the settings table\./,
  ],
  [
    'a value out of bounds',
    configOf([v('approval.count', 11, 'issue_refund')]),
    'out-of-bounds',
    /Approvers needed must lie between 0 and 10 approvers; 11 is outside/,
  ],
  [
    'a value of the wrong type',
    configOf([{ ...v('pause', 1), type: 'integer' }]),
    'wrong-type',
    /Pause takes a switch value; write the value as a switch\./,
  ],
  [
    'a step the code version does not have',
    configOf([v('approval.count', 1, 'send_mail')]),
    'unknown-step',
    /Approvers needed is set for step send_mail, which this code version does not have/,
  ],
  [
    'another agent',
    configOf([], { agent: 'billing' }),
    'other-agent',
    /for agent billing, not refund; make the config version for refund\./,
  ],
  [
    'a ready setting the code version gives no starting value',
    configOf([v('budget.month.money', eur(1))]),
    'not-declared-by-code',
    /Budget per month is not declared by this code version; remove it/,
  ],
  [
    'one setting set twice for one target',
    configOf([v('pause', true), v('pause', false)]),
    'duplicate-setting',
    /pause is set twice for one target; set it once\./,
  ],
]

for (const [what, config, code, sentence] of refusals)
  void test(`AC-13: ${what} does not fit, with one sentence naming the setting and the fix`, async () => {
    const refusal = only(fitOf(await codeOf(), config))
    assert.equal(refusal.code, code)
    assert.match(refusal.sentence, sentence)
  })

void test('AC-19: a budget in another currency does not fit and names a code version in it', async () => {
  const refusal = only(fitOf(await codeOf(), configOf([v('budget.run.money', eur(5, 'USD'))])))
  assert.equal(refusal.code, 'currency-differs')
  assert.match(refusal.sentence, /Budget per run is in EUR and USD.*ship a code version in USD\./)
})

void test('AC-34: only an exact lower case candidate host fits; case, wildcard, suffix and subdomain do not', async () => {
  const code = await codeOf()
  const hostOn = (host: string) => fitOf(code, configOf([v('host.on', true, host)]))
  const quoted = (host: string) => new RegExp(host.replace(/[.*]/g, '\\$&'))
  assert.equal(hostOn('api.shopify.com').ok, true)
  const wrong: [string, string][] = [
    ['API.shopify.com', 'host-not-exact'],
    ['*.shopify.com', 'host-not-exact'],
    ['shopify.com', 'host-not-candidate'],
    ['eu.api.shopify.com', 'host-not-candidate'],
    ['api.shopify.com.evil.example', 'host-not-candidate'],
  ]
  for (const [host, expected] of wrong) {
    const refusal = only(hostOn(host))
    assert.equal(refusal.code, expected, host)
    assert.match(refusal.sentence, quoted(host))
  }
})

void test('AC-34: a rollback pair switching on a host the code version removed does not fit', async () => {
  const rollback = configOf([v('host.on', true, 'api.shopify.com')], {
    sequence: 4,
    previous: `sha256:${'c'.repeat(64)}`,
  })
  assert.equal(fitOf(await codeOf(), rollback).ok, true)
  const refusal = only(fitOf(await codeOf({ hosts: [] }), rollback))
  assert.equal(refusal.code, 'host-not-candidate')
  assert.match(
    refusal.sentence,
    /Host api\.shopify\.com is not a candidate host of this code version/,
  )
})

/** Fit conformance pairs, shared with a Go port: a config version's values and fits or the refusal codes. */
const fitPairs = (
  json('conformance/settings-fit/cases.json') as {
    cases: { name: string; values: SettingValue[]; expected: string }[]
  }
).cases.map(({ name, values, expected }) => [name, values, expected] as const)

void test('AC-39: every fit conformance pair gets its expected answer', async () => {
  const code = await codeOf()
  for (const [name, values, expected] of fitPairs) {
    const fit = fitOf(code, configOf(values))
    assert.equal(fit.ok ? 'fits' : codes(fit).join(','), expected, name)
  }
})

void test('AC-42: every fitOf and codeSettingsOf refusal carries a stable code beside one sentence', async () => {
  const code = await codeOf()
  const all: { code: string; sentence: string }[] = fitPairs.flatMap(([, values]) => {
    const fit = fitOf(code, configOf(values))
    return fit.ok ? [] : fit.refusals
  })
  all.push(refusalOf(codeSettingsOf({}, 'refund')))
  assert.ok(all.length >= 8)
  for (const refusal of all) {
    assert.match(refusal.code, /^[a-z]+(-[a-z]+)+$/)
    assert.match(refusal.sentence, /^[A-Z].*\.$/)
  }
})
