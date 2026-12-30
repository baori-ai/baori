import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import { copyOf, keep } from './cli-support.js'

const plansIn = (root: string): string => join(root, '.baori', 'plans')

void test('AC-28: a malformed agent.yaml stops the build, and once fixed the rerun succeeds cleanly', async () => {
  const copy = copyOf('cli-shop')
  try {
    const file = join(copy.root, 'app/agents/alpha/agent.yaml')
    const good = readFileSync(file, 'utf8')
    writeFileSync(file, `${good}tools: [prints\n`)
    const failed = keep(copy.root)
    assert.equal(await main(['build'], failed), 1)
    assert.match(String(failed.errors[0]), /agent\.yaml is not a valid manifest: it does not parse/)
    assert.match(String(failed.errors[0]), /at line \d+, column \d+\./)
    assert.equal(
      existsSync(plansIn(copy.root)) && readdirSync(plansIn(copy.root)).length > 0,
      false,
    )
    writeFileSync(file, good)
    const fixed = keep(copy.root)
    assert.equal(await main(['build'], fixed), 0)
    assert.deepEqual(
      fixed.errors.filter((line) => !line.startsWith('notice: ')),
      [],
    )
    assert.deepEqual(readdirSync(plansIn(copy.root)).sort(), ['alpha.json', 'beta.json'])
  } finally {
    copy.drop()
  }
})
