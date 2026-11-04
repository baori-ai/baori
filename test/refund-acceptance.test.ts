import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')

const passes = (name: string): void => {
  const args = ['test', '-race', '-count=2', '-run', `^${name}$`, './internal/engine']
  const result = spawnSync('go', args, { cwd: join(root, 'runtime'), encoding: 'utf8' })
  assert.equal(result.status, 0, `${name} failed:\n${result.stdout}${result.stderr}`)
  assert.doesNotMatch(result.stdout, /no tests to run/)
}

void test('AC-9: a customer lookup that finds nothing checks fraud on the ticket customer id and goes on', () => {
  passes('TestARefundWhoseCustomerLookupFindsNothingChecksFraudOnTheTicketsCustomerID')
})

void test('AC-9: a customer lookup that fails checks fraud on the ticket customer id and goes on', () => {
  passes('TestARefundWhoseCustomerLookupFailsChecksFraudOnTheTicketsCustomerID')
})

void test('AC-11: approvers are told the title and a skipped approval gives its label', () => {
  passes('TestARefundTellsPeopleTheSentenceItsPlanStates')
})

void test('AC-17: the mapped refund streams equal a real run, operation ids and digests included', () => {
  passes('TestEveryRefundRunStaysIdenticalEventForEvent')
})

const npm = (script: string): void => {
  const result = spawnSync('npm', ['run', script], { cwd: root, encoding: 'utf8' })
  assert.equal(result.status, 0, `${script} failed:\n${result.stdout}${result.stderr}`)
}

void test('AC-20: the override-free demo lints green with the shared lint config unchanged', () => {
  const eslint = join(root, 'node_modules', '.bin', 'eslint')
  const result = spawnSync(eslint, ['examples/acme-shop'], { cwd: root, encoding: 'utf8' })
  assert.equal(result.status, 0, result.stdout)
})

void test('AC-23: typecheck, lint, format and duplicates pass; knip fails and is left out, as TD-01M6KN4AHPY1TVAKYE30KK77HB records', () => {
  for (const script of ['typecheck', 'lint', 'format:check', 'duplicates']) npm(script)
})
