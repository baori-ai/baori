// @obligation AC-4 AC-5 AC-6 AC-29 AC-30 AC-40 AC-42
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { conformanceFixtures, fixtureVerdict } from '../src/pinning/new-contracts.js'
import {
  checkCodeSettings,
  checkConfigVersion,
  readCodeSettings,
  readConfigVersion,
  settingsProblemCodes,
  type SettingsChecked,
} from '../src/settings/documents.js'

type Doc = Record<string, unknown>
interface Entry {
  key: string
  target?: string
  type: string
  value: unknown
}

const json = (path: string): Doc =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Doc
const first = (): Doc => json('conformance/config-version/pass/first-version.json')
const later = (): Doc => json('conformance/config-version/pass/later-version.json')
const withValues = (values: Entry[], base: Doc = first()): Doc => ({ ...base, values })
const withValue = (entry: Entry): Doc => withValues([entry])
const codes = (result: SettingsChecked<unknown>): string[] =>
  result.ok ? [] : result.problems.map((one) => one.code)
const messages = (result: SettingsChecked<unknown>): string =>
  result.ok ? '' : result.problems.map((one) => one.message).join(' ')

// Built at run time so no line of this file reads as a real key or token.
const fake = (head: string, length: number, fill = 'x'): string => head + fill.repeat(length)

const checkers = {
  'code-settings': { check: checkCodeSettings, read: readCodeSettings },
  'config-version': { check: checkConfigVersion, read: readConfigVersion },
} as const

// @obligation AC-4
void test('AC-4: every code-settings and config-version fixture gets its expected writer and reader verdict', () => {
  for (const [contract, { check, read }] of Object.entries(checkers)) {
    const fixtures = conformanceFixtures().filter((one) => one.contract === contract)
    assert.ok(
      fixtures.some((one) => one.kind === 'pass'),
      `${contract} has a pass fixture`,
    )
    assert.ok(
      fixtures.some((one) => one.kind === 'fail'),
      `${contract} has a fail fixture`,
    )
    for (const fixture of fixtures) {
      const label = `${contract}/${fixture.kind}/${fixture.name}`
      const wrote = check(fixture.value)
      assert.equal(wrote.ok, fixture.expect.writer, `${label} writer`)
      assert.equal(read(fixture.value).ok, fixture.expect.reader, `${label} reader`)
      const name = contract as 'config-version'
      assert.equal(fixtureVerdict(name, fixture.value, 'writer'), fixture.expect.writer, label)
      assert.equal(fixtureVerdict(name, fixture.value, 'reader'), fixture.expect.reader, label)
      assert.equal(codes(wrote)[0] ?? null, fixture.expect.code, `${label} code`)
    }
  }
})

// @obligation AC-5
void test('AC-5: a config version with an address where a role goes is refused with a sentence naming a role', () => {
  const result = checkConfigVersion(
    withValue({
      key: 'approval.roles',
      target: 'issue_refund',
      type: 'roles',
      value: ['ann@example.com'],
    }),
  )
  assert.deepEqual(codes(result), ['settings-address'])
  assert.match(messages(result), /Name a role, such as finance-lead, instead/)
})

// @obligation AC-5
void test('AC-5: a config version carrying a secret field or a person field is refused with a sentence', () => {
  const secret = checkConfigVersion({ ...first(), password: 'fake' })
  assert.deepEqual(codes(secret), ['settings-secret'])
  assert.match(messages(secret), /Remove it; secrets are set on the runtime only\./)
  const person = checkConfigVersion({ ...first(), email: 'fake' })
  assert.deepEqual(codes(person), ['settings-address'])
  assert.match(messages(person), /never a person\./)
})

// @obligation AC-5
void test('AC-5: neither settings schema declares a person or a secret field', () => {
  const names: string[] = []
  const walk = (node: unknown): void => {
    if (Array.isArray(node)) node.forEach(walk)
    else if (typeof node === 'object' && node !== null) {
      const { properties, ...rest } = node as Doc
      if (typeof properties === 'object' && properties !== null)
        names.push(...Object.keys(properties))
      Object.values(rest).forEach(walk)
      if (properties !== undefined) walk(properties)
    }
  }
  walk(json('schema/config-version.json'))
  walk(json('schema/code-settings.json'))
  assert.ok(names.includes('made_for'))
  assert.deepEqual(
    names.filter((one) =>
      /email|phone|person|people|user|secret|password|token|credential/i.test(one),
    ),
    [],
  )
})

// @obligation AC-6
void test('AC-6: one key set twice for one target is refused with a sentence that says keep one', () => {
  const twice: Entry = { key: 'approval.count', target: 'issue_refund', type: 'integer', value: 1 }
  const result = checkConfigVersion(withValues([twice, { ...twice, value: 2 }]))
  assert.deepEqual(codes(result), ['settings-duplicate'])
  assert.match(messages(result), /approval\.count for issue_refund is set twice\. Keep one value/)
  const otherStep = checkConfigVersion(withValues([twice, { ...twice, target: 'close_case' }]))
  assert.equal(otherStep.ok, true)
})

// @obligation AC-6
void test('AC-6: sequence 1 with a previous digest and a later sequence without one are refused', () => {
  const atFirst = checkConfigVersion({ ...first(), previous: `sha256:${'7a'.repeat(32)}` })
  assert.deepEqual(codes(atFirst), ['config-previous-at-first'])
  assert.match(messages(atFirst), /Remove previous\./)
  const { previous, ...noPrevious } = later()
  assert.equal(typeof previous, 'string')
  const missing = checkConfigVersion(noPrevious)
  assert.deepEqual(codes(missing), ['config-previous-missing'])
  assert.match(messages(missing), /sequence 2 needs previous\. Add the digest/)
})

// @obligation AC-6
void test('AC-6: a key outside the settings table is refused by the writer with a sentence', () => {
  const result = checkConfigVersion(withValue({ key: 'egret.workers', type: 'integer', value: 4 }))
  assert.deepEqual(codes(result), ['settings-key-unknown'])
  assert.match(messages(result), /egret\.workers is not in the settings table\. Use a key/)
})

// @obligation AC-6
void test('AC-6: a value whose type or target does not match its declaration is refused', () => {
  const type = checkConfigVersion(withValue({ key: 'pause', type: 'integer', value: 1 }))
  assert.deepEqual(codes(type), ['settings-type-mismatch'])
  assert.match(messages(type), /pause is a switch setting, not integer\./)
  const extra = checkConfigVersion(
    withValue({ key: 'pause', target: 'x', type: 'switch', value: true }),
  )
  assert.match(messages(extra), /pause is set for the whole agent\. Remove its target\./)
  const none = checkConfigVersion(withValue({ key: 'approval.count', type: 'integer', value: 1 }))
  assert.match(messages(none), /set for one step\. Add the step it is for as its target\./)
  const host = checkConfigVersion(withValue({ key: 'host.on', type: 'switch', value: true }))
  assert.deepEqual(codes(host), ['settings-target'])
})

const addressCases: [string, Entry, RegExp][] = [
  [
    'approver roles',
    { key: 'approval.roles', target: 's', type: 'roles', value: ['a@b.example'] },
    /Name a role/,
  ],
  [
    'escalate_to',
    { key: 'approval.escalate_to', target: 's', type: 'roles', value: ['a@b.example'] },
    /Name a role/,
  ],
  [
    'alert route',
    { key: 'alert.route', type: 'route', value: 'mailto:a@b.example' },
    /Write role:<role> or channel:<driver>/,
  ],
  [
    'notification channel',
    { key: 'approval.channel', target: 's', type: 'channel', value: 'a@b.example' },
    /Name a notification driver/,
  ],
  [
    'channel url',
    { key: 'approval.channel', target: 's', type: 'channel', value: 'https://hooks.example' },
    /Name a notification driver/,
  ],
]

for (const [place, entry, fix] of addressCases) {
  // @obligation AC-29
  void test(`AC-29: an address in the ${place} is refused with a sentence naming what to use instead`, () => {
    const result = checkConfigVersion(withValue(entry))
    assert.deepEqual(codes(result), ['settings-address'])
    assert.match(messages(result), fix)
  })
}

// @obligation AC-29
void test('AC-29: a phone number in any string value is refused as an address', () => {
  for (const phone of ['+31 6 1234 5678', 'call 555-123-4567']) {
    const result = checkConfigVersion(
      withValue({ key: 'schedule.label', type: 'label', value: phone }),
    )
    assert.deepEqual(codes(result), ['settings-address'], phone)
  }
})

// @obligation AC-29
void test('AC-29: a secret-looking token in any string value is refused with a sentence', () => {
  const tokens = [
    fake('sk-', 24),
    fake('ghp_', 24),
    fake('xoxb-', 16),
    fake('AKIA', 16, 'X'),
    `${fake('eyJ', 12)}.${fake('eyJ', 12)}.sig`,
    fake('', 32, 'ab'),
    fake('', 20, 'Q1'),
  ]
  for (const token of tokens) {
    const label = checkConfigVersion(
      withValue({ key: 'schedule.label', type: 'label', value: token }),
    )
    assert.deepEqual(codes(label), ['settings-secret'], token)
    assert.match(messages(label), /holds a secret\. Remove it/)
  }
  const role = { key: 'approval.roles', target: 's', type: 'roles', value: [fake('sk-', 24)] }
  assert.deepEqual(codes(checkConfigVersion(withValue(role))), ['settings-secret'])
})

// @obligation AC-29
void test('AC-29: model names with dates, cron schedules and roles are not taken for a phone or a secret', () => {
  const result = checkConfigVersion(
    withValues([
      {
        key: 'step.model',
        target: 'draft_reply',
        type: 'model',
        value: 'claude-3-5-sonnet-20241022',
      },
      { key: 'schedule.when', type: 'schedule', value: '30 10 15 12 1' },
      { key: 'alert.route', type: 'route', value: 'role:finance-lead' },
    ]),
  )
  assert.equal(result.ok, true, messages(result))
})

// @obligation AC-29
void test('AC-29: a code version candidate host with a scheme is refused naming the bare host form', () => {
  const doc = json('conformance/code-settings/pass/refund-agent.json')
  const result = checkCodeSettings({ ...doc, candidates: { hosts: ['https://api.shopify.com'] } })
  assert.deepEqual(codes(result), ['settings-address'])
  assert.match(messages(result), /Write the bare host name, such as api\.shopify\.com/)
})

const chainCases: [string, Doc, string][] = [
  ['sequence 0', { ...first(), sequence: 0 }, 'config-sequence'],
  ['a negative sequence', { ...first(), sequence: -3 }, 'config-sequence'],
  ['a malformed previous digest', { ...later(), previous: 'sha256:abc' }, 'config-previous-digest'],
  ['a class field', { ...first(), class: 'narrowing' }, 'config-computed-field'],
  ['a fits field', { ...first(), fits: true }, 'config-computed-field'],
  ['a confirmed field', { ...first(), confirmed: true }, 'config-computed-field'],
]

for (const [what, doc, code] of chainCases) {
  // @obligation AC-30
  void test(`AC-30: a config version with ${what} is refused with code ${code}`, () => {
    const result = checkConfigVersion(doc)
    assert.deepEqual(codes(result), [code])
    assert.equal(fixtureVerdict('config-version', doc, 'writer'), false)
  })
}

// @obligation AC-30
void test('AC-30: every fail fixture of both settings contracts names its rule and its code', () => {
  const fails = conformanceFixtures().filter(
    (one) =>
      one.kind === 'fail' &&
      (one.contract === 'config-version' || one.contract === 'code-settings'),
  )
  assert.ok(fails.length >= 6)
  for (const fixture of fails) {
    assert.equal(fixture.expect.rule, 'schema', fixture.name)
    assert.ok(settingsProblemCodes.includes(fixture.expect.code as 'settings-shape'), fixture.name)
    const check = fixture.contract === 'config-version' ? checkConfigVersion : checkCodeSettings
    assert.equal(codes(check(fixture.value))[0], fixture.expect.code, fixture.name)
  }
})

// @obligation AC-40
void test('AC-40: the reader accepts a setting key it does not know while the writer refuses it', () => {
  const doc = withValue({ key: 'egret.workers', type: 'integer', value: 4 })
  assert.equal(readConfigVersion(doc).ok, true)
  assert.deepEqual(codes(checkConfigVersion(doc)), ['settings-key-unknown'])
  const settings = json('conformance/code-settings/pass/refund-agent.json')
  const unknown = { ...settings, settings: [{ key: 'egret.workers', type: 'integer', value: 4 }] }
  assert.equal(readCodeSettings(unknown).ok, true)
  assert.deepEqual(codes(checkCodeSettings(unknown)), ['settings-key-unknown'])
})

// @obligation AC-42
void test('AC-42: every refusal carries a stable code beside a sentence that says the fix', () => {
  const refusals = [
    checkConfigVersion({}),
    checkConfigVersion('not a document'),
    readConfigVersion({}),
    checkCodeSettings({ doc_type: 'baori.code-settings' }),
    ...chainCases.map(([, doc]) => checkConfigVersion(doc)),
    ...addressCases.map(([, entry]) => checkConfigVersion(withValue(entry))),
  ]
  for (const result of refusals) {
    assert.equal(result.ok, false)
    for (const { code, message } of result.problems) {
      assert.ok(settingsProblemCodes.includes(code), code)
      assert.match(message, /^\S.*\.$/, message)
      assert.ok(!message.includes(String.fromCodePoint(0x2014)), message)
    }
  }
  assert.deepEqual(codes(checkConfigVersion({})).slice(0, 2), [
    'config-made-for',
    'config-sequence',
  ])
  assert.ok(codes(checkConfigVersion('not a document')).every((one) => one === 'settings-shape'))
})
