import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { DEBT_DIR, debts, FEATURE_PREFIXES, overviewOf } from './tech-debt/overview.js'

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

void test('AC-43: the feature-shaped entries are re-rated as follow-up (feature) and stay open', () => {
  const features = debts().filter((debt) => debt.feature)
  assert.deepEqual(
    features.map((debt) => debt.id.slice(0, 13)).sort(),
    FEATURE_PREFIXES.map((prefix) => prefix.slice(0, 13)).sort(),
  )
  for (const debt of features) {
    assert.equal(debt.kind, 'follow-up', debt.id)
    assert.equal(debt.status, 'open', debt.id)
    assert.ok(overview().includes(`[${debt.id}](${debt.file}) follow-up (feature),`), debt.id)
  }
})
