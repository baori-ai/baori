import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  DEBT_DIR,
  debts,
  FEATURE_PREFIXES,
  KINDS,
  overviewOf,
  STATUSES,
} from './tech-debt/overview.js'

const overview = (): string => readFileSync(join(DEBT_DIR, 'overview.md'), 'utf8')

// @obligation AC-45
void test('AC-43: overview.md matches the TD files in counts, severities and statuses', () => {
  const all = debts()
  assert.equal(overview(), overviewOf(all))
  const listed = overview().split('<!-- paqad:tech-debt:end -->')[0] ?? ''
  for (const debt of all) {
    assert.equal(listed.includes(`[${debt.id}]`), debt.status === 'open', debt.id)
    assert.ok(['open', 'closed'].includes(debt.status), debt.id)
  }
  for (const id of ['TD-01M6ZFH7QS', 'TD-01M6H4M77A', 'TD-01M6KN4AHP', 'TD-01M6REMJCS'])
    assert.ok(!overview().includes(id), id)
})

// @obligation AC-80
// @obligation EA-80
void test('AC-80: the two debts the Egret asks change closes are closed and gone from the overview', () => {
  const all = debts()
  for (const id of ['TD-01M8Q4Y8NANSQDSEPB084ND3BX', 'TD-01M8RFT9D47N3J102FCRD95GCD']) {
    assert.equal(all.find((debt) => debt.id === id)?.status, 'closed', id)
    assert.ok(!overview().includes(`[${id}]`), id)
  }
  assert.equal(overview(), overviewOf(all))
})

void test('AC-43: every TD file holds a kind, severity and status paqad reads, so none drops out of the overview', () => {
  for (const debt of debts()) {
    assert.ok(KINDS.includes(debt.kind), `${debt.id} kind ${debt.kind}`)
    assert.ok(['high', 'medium', 'low'].includes(debt.severity), `${debt.id} severity`)
    assert.ok(STATUSES.includes(debt.status), `${debt.id} status`)
    assert.ok(/^\d{4}-\d\d-\d\dT/.test(debt.createdAt), `${debt.id} created_at`)
  }
})

void test('AC-43: the feature-shaped entries are re-rated as follow-up (feature) and stay open', () => {
  const features = debts().filter((debt) => debt.feature)
  assert.deepEqual(
    features.map((debt) => debt.id.slice(0, 13)).sort(),
    FEATURE_PREFIXES.map((prefix) => prefix.slice(0, 13)).sort(),
  )
  for (const debt of features) {
    assert.equal(debt.kind, 'follow-up', debt.id)
    const listed = overview().includes(`[${debt.id}](${debt.file}) follow-up (feature),`)
    if (debt.status === 'closed') {
      assert.ok(debt.closedReason.length > 0 && !listed, debt.id)
      continue
    }
    assert.equal(debt.status, 'open', debt.id)
    assert.ok(listed, debt.id)
  }
})

void test('AC-51: the tech-debt index holds one open item stating that no real published outside package is listed yet', () => {
  const found = debts().filter(
    (debt) =>
      debt.status === 'open' && /no real published outside package is listed yet/i.test(debt.title),
  )
  assert.equal(found.length, 1, found.map((debt) => debt.id).join(', '))
  const [item] = found
  assert.ok(item !== undefined)
  assert.ok(overview().includes(`[${item.id}](${item.file})`), `${item.id} is not in the index`)
  const body = readFileSync(join(DEBT_DIR, item.file), 'utf8')
  assert.match(body, /D-01M7JCF4YGGJZDD6CQWSV9D219/)
  assert.match(body, /proven end to end on a test fixture/)
})

void test('AC-43: the debts of Phase C hold each of their section headings once', () => {
  const phaseC = [
    'TD-01M7SPH5Z51RBBJM3D516VZR2N',
    'TD-01M7SPTS2H19VBTB82ZB636FMC',
    'TD-01M7SXQT2PFBD1QXCE230HNHQR',
  ]
  for (const id of phaseC) {
    const headings = readFileSync(join(DEBT_DIR, `${id}.md`), 'utf8')
      .split('\n')
      .filter((line) => line.startsWith('## '))
    assert.equal(new Set(headings).size, headings.length, `${id} repeats a heading`)
  }
})

// @obligation AC-60
void test('AC-60: the tech-debt items the real-AWS fixes close are closed and the overview lists none of them', () => {
  const fixed = [
    'TD-01M86VNJ400XH15GRSK9YDB4FV',
    'TD-01M87HTKWDEX570Y91D63Y8EPY',
    'TD-01M87HTMACH6NQG3H7T7JRXY6X',
    'TD-01M87HTMR7E7NW8XV6ZTKWDP0T',
    'TD-01M87HTN6ACA9V37RCN3RD8VRE',
    'TD-01M87576FMQ5Y9MSPS83WAYSVV',
    'TD-01M87HTNKK4EHXD9PHTH5VQF41',
  ]
  const all = debts()
  const listed = overview().split('<!-- paqad:tech-debt:end -->')[0] ?? ''
  for (const id of fixed) {
    const debt = all.find((one) => one.id === id)
    assert.equal(debt?.status, 'closed', id)
    assert.ok(debt.closedReason !== '', `${id} has no closing reason`)
    assert.ok(!listed.includes(id), `${id} is still listed as open`)
  }
  assert.equal(overview(), overviewOf(all))
})
