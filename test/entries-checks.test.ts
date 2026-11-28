import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { baori, inTemp, judgedIn, put, repoRoot } from './rule-support/rule-temp-project.js'

const rule = baori('security-by-default/002-no-open-route')
const open = "entry.http('/status', Status).public()\n"
const none = "entry.group({ by: 'none' }, () => undefined)\n"

void test('AC-30: the open-route rule fires on .public() and by none outside the example, test fixtures included, and is silent in the example', () => {
  inTemp((dir) => {
    put(dir, 'entries/agents.ts', open)
    put(dir, 'entries/group.ts', none)
    put(dir, 'examples/acme-shop/agents/entries/agents.ts', open)
    put(dir, 'packages/baori/src/entries/entry.ts', open)
    put(dir, 'test/__fixtures__/shop/entries/agents.ts', open)
    const findings = judgedIn(dir, rule, [
      'entries/agents.ts',
      'entries/group.ts',
      'examples/acme-shop/agents/entries/agents.ts',
      'packages/baori/src/entries/entry.ts',
      'test/__fixtures__/shop/entries/agents.ts',
    ])
    assert.deepEqual(
      findings.map((finding) => finding.file),
      ['entries/agents.ts', 'entries/group.ts', 'test/__fixtures__/shop/entries/agents.ts'],
    )
  })
})

const read = (file: string): string => readFileSync(join(repoRoot, file), 'utf8')

void test('AC-28: every root fixture that starts a run has a route and sends a key, and no bypass exists', () => {
  const guard = read('test/worker-guard.ts')
  assert.match(guard, /'--entries', routesFor\(plans\)/)
  assert.match(guard, /authorization: `Bearer \$\{devKey\}`/)
  assert.match(
    read('test/__fixtures__/cli-project/app/agents/solo/agent.yaml'),
    /^entry: \[http\]$/m,
  )
  assert.match(
    read('test/__fixtures__/cli-project/entries/agents.ts'),
    /entry\.http\('\/solo', Solo\)/,
  )
  assert.match(read('test/cli-harness.ts'), /authorization: 'Bearer DEV_KEY'/)
  const server = read('runtime/internal/server/door.go')
  assert.doesNotMatch(server, /Origin|X-Forwarded-For/)
})

void test('AC-1: npm test runs every workspace, the root tooling tests and the Go tests', () => {
  const scripts = (JSON.parse(read('package.json')) as { scripts: Record<string, string> }).scripts
  assert.equal(
    scripts.test,
    'npm run test --workspaces --if-present && npm run test:tooling && npm run test:go',
  )
  assert.equal(
    scripts['test:go'],
    'cd runtime && node ../scripts/go-test-budget.mjs go test -race -covermode=atomic ' +
      '-coverprofile=coverage.out ./... && cd .. && ' +
      'node scripts/go-coverage-floor.mjs runtime/coverage.out runtime',
  )
  assert.equal(scripts.rules, 'node scripts/rules.mjs')
})
