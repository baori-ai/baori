import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { DEBT_DIR } from './tech-debt/overview.js'

const CLOSED = [
  'TD-01M75N51V1SEXHWX8P66NCJ2NN',
  'TD-01M70H54Z36AZN3H3CT0Z9SHPJ',
  'TD-01M6HPC6442RSCZHFHGAGKVQT6',
  'TD-01M6HPC85528Z041Z796RKFK3V',
]
const OPENED = [
  'TD-01M7GQ4HDR6Z0S9N2V5B3K8XWE',
  'TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA',
  'TD-01M7GQ4JRX3D9F6H0K2M5P8S1V',
  'TD-01M7GQ4K8Y1C4E7G9J2M5Q8T0W',
]

const debt = (id: string): string => readFileSync(join(DEBT_DIR, `${id}.md`), 'utf8')

void test('AC-47: the four live executor debts are closed, each naming the tests that prove it', () => {
  for (const id of CLOSED) {
    const text = debt(id)
    assert.match(text, /^status: "closed"$/mu, id)
    assert.match(text, /^closed_reason: ".*Tests: .*Test/mu, id)
  }
})

void test('AC-47: each accepted limit is an open debt naming its pinning test, and the log holds them', () => {
  const log = readFileSync(join(DEBT_DIR, '..', '..', 'decisions-during-build.md'), 'utf8')
  assert.ok(
    log.includes('## 2026-11-14: The live executor, connector tools run live behind the fence'),
  )
  for (const id of OPENED) {
    const text = debt(id)
    assert.match(text, /^status: "open"$/mu, id)
    assert.match(text, /Pinned by .*(Test|test)/u, id)
    assert.ok(log.includes(id), id)
  }
})
