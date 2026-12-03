// @obligation AC-17 AC-39
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { classifyChange, type ChangeClass } from '../src/settings/classify.js'
import { declarationOf } from '../src/settings/declarations.js'
import { settingTableData, type SettingKey, type SettingValue } from '../src/types.js'

interface Pair {
  key: SettingKey
  target?: string
  old: SettingValue['value']
  new: SettingValue['value']
  class: ChangeClass
}

const file = new URL('../conformance/settings-classify/cases.json', import.meta.url)
const pairs = (JSON.parse(readFileSync(file, 'utf8')) as { cases: Pair[] }).cases

void test('AC-17: every settingTable row has at least one classify conformance pair', () => {
  for (const declared of settingTableData) {
    assert.ok(
      pairs.some((pair) => pair.key === declared.key),
      `${declared.key} has a pair`,
    )
  }
})

void test('AC-39: every classify conformance pair gets its expected class', () => {
  for (const pair of pairs) {
    const declared = declarationOf(pair.key) ?? assert.fail(pair.key)
    const written = (value: SettingValue['value']): SettingValue => {
      const typed = { key: pair.key, type: declared.type, value } as SettingValue
      return pair.target === undefined ? typed : { ...typed, target: pair.target }
    }
    const classed = classifyChange(declared, written(pair.old), written(pair.new))
    assert.deepEqual(classed.ok && classed.class, pair.class, JSON.stringify(pair))
  }
})
