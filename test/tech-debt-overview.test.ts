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
