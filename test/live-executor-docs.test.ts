import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const docs = join(dirname(fileURLToPath(import.meta.url)), '..', 'docs')
const read = (path: string): string => readFileSync(join(docs, path), 'utf8')

const POLICY = [
  'live.timeout',
  'live.retries',
  'live.maxAnswer',
  'live.ports',
  'live.idempotencyHeader',
]

void test('AC-51: the running-connectors-live page exists and the connectors README links to it', () => {
  assert.ok(existsSync(join(docs, 'instructions/connectors/live.md')))
  assert.match(
    read('instructions/connectors/README.md'),
    /\[Running connectors live\]\(live\.md\)/u,
  )
  assert.doesNotMatch(
    read('instructions/connectors/README.md'),
    /live HTTP calls are not built yet/u,
  )
})

void test('AC-51: the guard-command technical page carries the policy keys and the refusal sentences', () => {
  const page = read('modules/guard/features/guard-command/technical.md')
  for (const key of POLICY) assert.ok(page.includes(`\`${key}\``), key)
  for (const sentence of [
    'which a live run never reaches',
    'the answer is larger than the connection allows',
    "reached the step's time limit",
    'the guard cannot call this tool live',
    'guard tools --connections',
  ])
    assert.ok(page.includes(sentence), sentence)
})

void test('AC-51: the cli technical page carries the setting, the policy keys and the doctor line', () => {
  const page = read('modules/framework/features/cli/technical.md')
  assert.ok(page.includes('`dev.liveTools`'))
  assert.ok(page.includes('Tools, as the guard calls them in a live run:'))
  assert.ok(page.includes('● live-callable'))
  for (const key of ['timeout', 'retries', 'maxAnswer', 'ports', 'idempotencyHeader'])
    assert.ok(page.includes(`\`${key}\``), key)
})
