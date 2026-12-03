// @obligation AC-33
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { declarationOf } from '../src/settings/declarations.js'
import { fitOf } from '../src/settings/fit.js'
import type { CodeSettings, ConfigVersion, SettingValue } from '../src/types.js'

const json = (path: string): unknown =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8'))
const code = json('examples/code-settings/refund-agent.json') as CodeSettings
const config = json('examples/config-version/first-version.json') as ConfigVersion

/** A value written with the type its declaration names. */
function v(key: string, value: SettingValue['value'], target?: string): SettingValue {
  const one = { key, type: declarationOf(key)?.type, value } as SettingValue
  return target === undefined ? one : { ...one, target }
}

const waiting = [
  v('step.model', 'claude-small', 'issue_refund'),
  v('schedule.when', '0 9 * * 1'),
  v('schedule.label', 'Mondays'),
  v('alert.route', 'role:finance-lead'),
  v('approval.remind_after', '4h', 'issue_refund'),
  v('approval.escalate_after', '1d', 'issue_refund'),
  v('approval.escalate_to', ['finance-lead'], 'issue_refund'),
  v('budget.park.most', { amount_minor: 1000, currency: 'EUR' }),
  v('budget.park.wait', '2d'),
]

void test('AC-33: every setting the release cannot carry yet is a waiting row with its change rule kept', () => {
  for (const { key } of waiting) {
    const row = declarationOf(key)
    assert.equal(row?.status, 'waiting', key)
    assert.notEqual(row.change, undefined, key)
  }
})

void test('AC-33: model, schedule, alert route, reminders, escalation and parking do not fit yet', () => {
  for (const value of waiting) {
    const fit = fitOf(code, { ...config, values: [value] })
    assert.ok(!fit.ok, value.key)
    assert.deepEqual(
      fit.refusals.map((one) => [one.code, one.key]),
      [['not-declared-yet', value.key]],
    )
    const [refusal] = fit.refusals
    assert.match(refusal?.sentence ?? '', /not yet declared by any code version/)
    assert.match(refusal?.sentence ?? '', /it arrives when a code version declares it/)
  }
})
