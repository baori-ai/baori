// @obligation AC-7 AC-8 AC-9 AC-10 AC-17 AC-18 AC-19 AC-31 AC-41 AC-42
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { classifyChange, classifyConfigChange, needsOwner } from '../src/settings/classify.js'
import type { ChangeClass, ChangeRow, Classed, ConfigChange } from '../src/settings/classify.js'
import { declarationOf, durationSeconds, settingTable } from '../src/settings/declarations.js'
import { valueProblem } from '../src/settings/declarations.js'
import { settingTableData, type SettingDeclaration, type SettingKey } from '../src/types.js'
import type { SettingValue } from '../src/types.js'

type Node = Record<string, unknown>
type Raw = SettingValue['value']

const json = (path: string): Node =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Node
const row = (key: SettingKey): SettingDeclaration => declarationOf(key) ?? assert.fail(key)
const eur = (amount_minor: number): Raw => ({ amount_minor, currency: 'EUR' })
const targetOf = { agent: undefined, step: 'refund', host: 'api.example.com' }

/** A value of one setting, written with the declared type and target. */
function valueOf(key: SettingKey, value: Raw): SettingValue {
  const declared = row(key)
  const target = targetOf[declared.target]
  const written: SettingValue = { key, type: declared.type, value }
  return target === undefined ? written : { ...written, target }
}

/** Classes one change of one setting, failing the test when it is refused. */
function classOf(key: SettingKey, from: Raw, to: Raw): ChangeClass {
  const classed = classifyChange(row(key), valueOf(key, from), valueOf(key, to))
  assert.ok(classed.ok, `${key} is classed: ${JSON.stringify(classed)}`)
  return classed.class
}

/** Five cron fields of digits, n characters long in all, for the schedule bounds. */
function scheduleOf(length: number): string {
  if (length < 9) return '*'.repeat(length)
  const sizes = [1, 1, 1, 1, 1].map((s, i) => s + Math.min(39, Math.max(0, length - 9 - 39 * i)))
  return sizes.map((size) => '0'.repeat(size)).join(' ')
}

const text = (first: string, n: number): string => first.repeat(Math.min(n, 1)).padEnd(n, 'x')
const route = (n: number): string =>
  n <= 68 ? `role:${'r'.repeat(Math.max(0, n - 5))}` : `channel:${'c'.repeat(n - 8)}`

/** Makes a value whose measure in its declaration's unit is exactly n. */
const makers: Record<SettingDeclaration['type'], (n: number) => Raw> = {
  switch: (n) => n === 1,
  integer: (n) => n,
  money: eur,
  duration: (n) => `${String(n)}s`,
  roles: (n) => Array.from({ length: n }, (_, i) => `role-${String(i)}`),
  channel: (n) => text('c', n),
  model: (n) => text('m', n),
  label: (n) => text('L', n),
  route,
  schedule: scheduleOf,
}

void test('AC-7: settingTable is the settingTable const of code-settings.json and its keys are unique', () => {
  const defs = json('schema/code-settings.json').$defs as Record<string, Node>
  assert.deepEqual(settingTable, defs.settingTable?.const)
  assert.equal(settingTable, settingTableData)
  const keys = settingTable.map((declared) => declared.key)
  assert.equal(new Set(keys).size, keys.length)
})

void test('AC-7: declarationOf gives the row of a known key and undefined for an unknown key', () => {
  for (const declared of settingTable) assert.equal(declarationOf(declared.key), declared)
  assert.equal(declarationOf('budget.day.money'), undefined)
})

void test('AC-8: a lower budget, pause on, a host off and more approvers required are narrowing', () => {
  assert.equal(classOf('budget.month.money', eur(8000), eur(5000)), 'narrowing')
  assert.equal(classOf('pause', false, true), 'narrowing')
  assert.equal(classOf('host.on', true, false), 'narrowing')
  assert.equal(classOf('approval.count', 1, 2), 'narrowing')
})

void test('AC-8: a raised budget, fewer approvers, approval removed, host on and pause off are widening', () => {
  assert.equal(classOf('budget.run.money', eur(500), eur(800)), 'widening')
  assert.equal(classOf('approval.count', 2, 1), 'widening')
  assert.equal(classOf('approval.count', 1, 0), 'widening')
  assert.equal(classOf('host.on', false, true), 'widening')
  assert.equal(classOf('pause', true, false), 'widening')
})

void test('AC-8: a label change and equal values are equivalent', () => {
  assert.equal(classOf('schedule.label', 'Morning run', 'Early run'), 'equivalent')
  assert.equal(classOf('budget.run.money', eur(500), eur(500)), 'equivalent')
  assert.equal(classOf('step.model', 'small', 'small'), 'equivalent')
})

void test('AC-8: a change of model per step, alert route or schedule is unknown and needs the owner', () => {
  assert.equal(classOf('step.model', 'small', 'large'), 'unknown')
  assert.equal(classOf('alert.route', 'role:finance', 'channel:email'), 'unknown')
  assert.equal(classOf('schedule.when', '0 9 * * *', '0 8 * * *'), 'unknown')
  const all = ['unknown', 'widening', 'narrowing', 'equivalent'] as const
  assert.deepEqual(all.map(needsOwner), [true, true, false, false])
})

void test('AC-18: a remind or escalate time moved sooner is narrowing and later widening', () => {
  assert.equal(classOf('approval.remind_after', '2h', '1h'), 'narrowing')
  assert.equal(classOf('approval.remind_after', '1h', '1d'), 'widening')
  assert.equal(classOf('approval.escalate_after', '1d', '12h'), 'narrowing')
  assert.equal(classOf('approval.escalate_after', '12h', '2d'), 'widening')
})

void test('AC-18: max runs per day and park most lower narrow and higher widen; a wait change is unknown', () => {
  assert.equal(classOf('budget.park.wait', '1h', '2h'), 'unknown')
  assert.equal(classOf('budget.park.wait', '2h', '1h'), 'unknown')
  assert.equal(classOf('runs.max_per_day', 100, 50), 'narrowing')
  assert.equal(classOf('runs.max_per_day', 50, 100), 'widening')
  assert.equal(classOf('budget.park.most', eur(2000), eur(1000)), 'narrowing')
  assert.equal(classOf('budget.park.most', eur(1000), eur(2000)), 'widening')
})

void test('AC-18: swapping one approver role for another at the same count is unknown', () => {
  assert.equal(classOf('approval.roles', ['finance'], ['support']), 'unknown')
  assert.equal(classOf('approval.roles', ['finance'], ['finance', 'support']), 'widening')
  assert.equal(classOf('approval.roles', ['finance', 'support'], ['support']), 'narrowing')
  assert.equal(classOf('approval.roles', ['finance', 'ops'], ['ops', 'finance']), 'equivalent')
})

/** Each row's case: a low and a high value, and the class of going up and of going down. */
type Case = [low: Raw, high: Raw, up: ChangeClass, down: ChangeClass]
const [W, N, U] = ['widening', 'narrowing', 'unknown'] as const

const cases: Record<SettingKey, Case> = {
  'host.on': [false, true, W, N],
  'budget.run.money': [eur(100), eur(900), W, N],
  'budget.month.money': [eur(1000), eur(9000), W, N],
  'budget.park.most': [eur(100), eur(900), W, N],
  'budget.park.wait': ['1h', '1d', U, U],
  'approval.count': [1, 2, N, W],
  'approval.roles': [['a'], ['a', 'b'], W, N],
  'approval.remind_after': ['1h', '1d', W, N],
  'approval.escalate_after': ['1h', '1d', W, N],
  'approval.escalate_to': [['a'], ['a', 'b'], W, N],
  'approval.channel': ['email', 'slack', U, U],
  pause: [false, true, N, W],
  'runs.max_per_day': [10, 100, W, N],
  'step.model': ['small', 'large', U, U],
  'schedule.when': ['0 9 * * *', '0 8 * * 1', U, U],
  'schedule.label': ['Morning', 'Daily', 'equivalent', 'equivalent'],
  'alert.route': ['role:finance', 'channel:email', U, U],
}

void test('AC-17: every settingTable row has a narrowing and a widening case, or its fixed class case', () => {
  for (const declared of settingTableData) {
    const rowCase = cases[declared.key] as Case | undefined
    assert.ok(rowCase, `${declared.key} has a classify case; add one when a row is added`)
    const [low, high, up, down] = rowCase
    assert.equal(classOf(declared.key, low, high), up, `${declared.key} going up`)
    assert.equal(classOf(declared.key, high, low), down, `${declared.key} going down`)
    const directed = [up, down].sort().join() === 'narrowing,widening'
    assert.ok(directed || (up === down && up !== 'narrowing' && up !== 'widening'), declared.key)
  }
})

void test('AC-41: a value at either inclusive bound is accepted and one step past either is refused', () => {
  for (const declared of settingTableData) {
    const { min, max } = declared.bounds
    const at = (n: number): SettingValue => valueOf(declared.key, makers[declared.type](n))
    for (const n of [min, max]) assert.equal(valueProblem(declared, at(n)), undefined, declared.key)
    if (declared.type === 'switch') continue
    for (const n of [min - 1, max + 1].filter((step) => step >= 0)) {
      const classed = classifyChange(declared, undefined, at(n))
      assert.equal(classed.ok || classed.code, 'out-of-bounds', `${declared.key} at ${String(n)}`)
    }
  }
})

void test('AC-41: the max runs per day bounds equal the limits of environments.json', () => {
  const path = '$defs environmentEntry properties limits properties max_runs_per_day'.split(' ')
  const runs = path.reduce<Node>((node, key) => node[key] as Node, json('schema/environments.json'))
  assert.deepEqual(row('runs.max_per_day').bounds, { min: runs.minimum, max: runs.maximum })
  assert.deepEqual(row('runs.max_per_day').bounds, { min: 1, max: 10000000 })
})

void test('AC-41: one hour and sixty minutes are the same length, so the change is equivalent', () => {
  assert.equal(durationSeconds('1h'), durationSeconds('60m'))
  assert.equal(durationSeconds('1w'), 604800)
  assert.equal(durationSeconds('an hour'), undefined)
  assert.equal(classOf('approval.remind_after', '1h', '60m'), 'equivalent')
  assert.equal(classOf('budget.park.wait', '1d', '24h'), 'equivalent')
})

const classify = (key: string, old?: SettingValue, next?: SettingValue): Classed =>
  classifyChange(declarationOf(key), old, next)
/** The refusal as its stable code and its sentence, or classed when it was not refused. */
const told = (classed: Classed): string =>
  classed.ok ? 'classed' : `${classed.code}: ${classed.sentence}`

void test('AC-9 AC-42: an undeclared key is refused with a code and a sentence, never classed', () => {
  const stray = { key: 'budget.day.money', type: 'money', value: eur(1) } as unknown as SettingValue
  assert.match(told(classify('budget.day.money', undefined, stray)), /^undeclared-setting: budget/)
  const change = classifyConfigChange(undefined, [stray], [])
  assert.equal(change.ok || change.code, 'undeclared-setting')
})

void test('AC-9 AC-42: a value of the wrong type or the wrong shape is refused, never classed', () => {
  const asText = { ...valueOf('approval.count', 1), type: 'label' } as const
  assert.match(told(classify('approval.count', asText)), /^wrong-type: Approvers needed takes/)
  assert.match(told(classify('approval.count', valueOf('approval.count', 1.5))), /^wrong-type: /)
  const late = valueOf('approval.remind_after', '1 hour')
  assert.match(told(classify('approval.remind_after', late)), /^wrong-type: First reminder/)
  const address = valueOf('approval.roles', ['ann@example.com'])
  assert.match(told(classify('approval.roles', address)), /^wrong-type: .* roles shape; .*\.$/)
})

void test('AC-9 AC-42: a value of the declared type but another kind of value is refused', () => {
  const kinds: Partial<Record<SettingKey, Raw>> = {
    pause: 1,
    'budget.run.money': 500,
    'approval.remind_after': 60,
    'approval.roles': 'finance',
    'approval.channel': ['email'],
    'approval.count': '1',
  }
  for (const [key, value] of Object.entries(kinds) as [SettingKey, Raw][])
    assert.match(told(classify(key, valueOf(key, value))), /^wrong-type: .*\.$/, key)
})

void test('AC-9 AC-42: a value outside the enforced bounds is refused with the bounds in its sentence', () => {
  const [one, eleven] = [valueOf('approval.count', 1), valueOf('approval.count', 11)]
  assert.match(told(classify('approval.count', one, eleven)), /^out-of-bounds: .* 0 and 10 /)
  const [none, five] = [valueOf('runs.max_per_day', 0), valueOf('runs.max_per_day', 5)]
  assert.match(told(classify('runs.max_per_day', none, five)), /^out-of-bounds: Most runs/)
})

void test('AC-42: a value of another setting or for a wrong target is refused with a code', () => {
  assert.match(told(classify('approval.count', valueOf('pause', true))), /^other-setting: /)
  const stepless: SettingValue = { key: 'approval.count', type: 'integer', value: 1 }
  assert.match(told(classify('approval.count', stepless)), /^wrong-target: .* one step; /)
  const targeted = { ...valueOf('pause', true), target: 'refund' }
  assert.match(told(classify('pause', targeted)), /^wrong-target: .* whole agent; /)
  const other = { ...valueOf('approval.count', 2), target: 'invoice' }
  const old = valueOf('approval.count', 1)
  assert.match(told(classify('approval.count', old, other)), /refund and invoice; /)
})

void test('AC-8 AC-42: a host is switched on only by an exact lower case name without a wildcard', () => {
  for (const target of ['API.example.com', '*.example.com']) {
    const on = { ...valueOf('host.on', true), target }
    assert.match(told(classify('host.on', undefined, on)), /^host-not-exact: .*wildcard\.$/)
  }
})

void test('AC-19 AC-42: money in two currencies is refused and never compared', () => {
  const usd = valueOf('budget.run.money', { amount_minor: 500, currency: 'USD' })
  const classed = classify('budget.run.money', valueOf('budget.run.money', eur(500)), usd)
  assert.match(told(classed), /^currency-differs: .*EUR and USD.* code version in USD\.$/)
})

const shown = (value: Raw | undefined): string =>
  typeof value === 'object' && !Array.isArray(value) ? String(value.amount_minor) : String(value)
/** Each change row as one line, like 'budget.month.money: 5000 to 8000 (widening)'. */
const lineOf = ({ key, target, old, new: to, class: change }: ChangeRow): string =>
  `${key}${target === undefined ? '' : `@${target}`}: ${shown(old)} to ${shown(to)} (${change})`
const lines = (change: ConfigChange): string[] =>
  change.ok ? change.rows.map(lineOf) : [change.code]

const refund = (value: number): SettingValue => valueOf('approval.count', value)
const budget = (amount: number): SettingValue => valueOf('budget.month.money', eur(amount))

void test('AC-10: classifyConfigChange lists each changed key with target, old, new and class', () => {
  const change = classifyConfigChange([refund(1), budget(5000)], [refund(2), budget(8000)], [])
  assert.ok(change.ok)
  assert.deepEqual(change.rows, [
    { key: 'approval.count', target: 'refund', old: 1, new: 2, class: 'narrowing' },
    { key: 'budget.month.money', old: eur(5000), new: eur(8000), class: 'widening' },
  ])
  assert.deepEqual([change.class, change.needsOwner], ['widening', true])
})

void test('AC-10: any unknown change makes the overall class need the owner', () => {
  const model = (name: string): SettingValue => valueOf('step.model', name)
  const change = classifyConfigChange([refund(1), model('small')], [refund(2), model('large')], [])
  assert.deepEqual(change.ok && [change.class, change.needsOwner], ['unknown', true])
})

void test('AC-10: a change that only narrows needs no owner and equal documents give no rows', () => {
  const narrow = classifyConfigChange([budget(5000)], [budget(4000)], [])
  assert.deepEqual(narrow.ok && [narrow.class, narrow.needsOwner], ['narrowing', false])
  const same = classifyConfigChange([refund(1), budget(5000)], [budget(5000), refund(1)], [])
  assert.deepEqual(same, { ok: true, rows: [], class: 'equivalent', needsOwner: false })
})

void test('AC-10: classifyConfigChange is pure and gives the same answer twice without changing its input', () => {
  const [previous, next] = [[refund(1)], [refund(0)]]
  const frozen = JSON.stringify([previous, next])
  assert.deepEqual(
    classifyConfigChange(previous, next, []),
    classifyConfigChange(previous, next, []),
  )
  assert.equal(JSON.stringify([previous, next]), frozen)
})

void test('AC-10 AC-42: a setting written twice for one target or out of bounds is refused', () => {
  const twice = classifyConfigChange(undefined, [refund(1), refund(2)], [])
  assert.match(twice.ok ? '' : `${twice.code}: ${twice.sentence}`, /^duplicate-setting: .*once\.$/)
  assert.deepEqual(lines(classifyConfigChange([budget(1)], [budget(-1)], [])), ['out-of-bounds'])
})

void test('AC-31: a first config version is classed against the code version starting values', () => {
  const change = classifyConfigChange(
    undefined,
    [budget(8000), refund(1)],
    [budget(5000), refund(1)],
  )
  assert.deepEqual(lines(change), ['budget.month.money: 5000 to 8000 (widening)'])
})

void test('AC-31: a key left out returns to its starting value and is classed against it', () => {
  const change = classifyConfigChange([budget(3000)], [], [budget(5000)])
  assert.deepEqual(lines(change), ['budget.month.money: 3000 to 5000 (widening)'])
  assert.deepEqual(lines(classifyConfigChange([budget(5000)], [], [budget(5000)])), [])
})

void test('AC-31: a framework starting value counts when the code states none', () => {
  const change = classifyConfigChange(undefined, [valueOf('pause', true)], [])
  assert.deepEqual(lines(change), ['pause: false to true (narrowing)'])
  const runs = classify('runs.max_per_day', undefined, valueOf('runs.max_per_day', 100))
  assert.deepEqual(runs, { ok: true, class: 'narrowing' })
})

void test('AC-31: a framework starting value of a step setting is set for the same step', () => {
  const perStep: SettingDeclaration = { ...row('runs.max_per_day'), target: 'step' }
  const value = { ...valueOf('runs.max_per_day', 5), target: 'refund' }
  assert.deepEqual(classifyChange(perStep, undefined, value), { ok: true, class: 'narrowing' })
})

void test('AC-31: with no starting value a newly set or left out key is unknown, never equivalent', () => {
  const set = classifyConfigChange(undefined, [budget(5000)], [])
  assert.deepEqual(lines(set), ['budget.month.money: undefined to 5000 (unknown)'])
  assert.equal(set.ok && set.needsOwner, true)
  const left = classifyConfigChange([budget(5000)], [], [])
  assert.deepEqual(lines(left), ['budget.month.money: 5000 to undefined (unknown)'])
  assert.equal(told(classify('approval.count', undefined, refund(2))), 'classed')
  assert.deepEqual(classify('approval.count', refund(1)), { ok: true, class: 'unknown' })
})

void test('AC-31: a host switched on in the first version is widening against its starting value', () => {
  const host = valueOf('host.on', true)
  const change = classifyConfigChange(undefined, [host], [{ ...host, value: false }])
  assert.deepEqual(lines(change), ['host.on@api.example.com: false to true (widening)'])
  assert.deepEqual(lines(classifyConfigChange(undefined, [host, host], [])), ['duplicate-setting'])
})
