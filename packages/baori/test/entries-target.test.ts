import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildFlagsOf } from '../src/cli/parse-flags.js'
import { main } from '../src/cli/main.js'
import { copyOf, keep } from './cli-support.js'

const openFile = [
  "import { entry } from '../../../../src/index.js'",
  "import Alpha from '../app/agents/alpha/Alpha.js'",
  '',
  "entry.http('/open', Alpha).public()",
  '',
].join('\n')

async function withOpenRoute(body: (root: string) => Promise<void>): Promise<void> {
  const copy = copyOf('entries-shop')
  try {
    writeFileSync(join(copy.root, 'entries', 'open.ts'), openFile)
    await body(copy.root)
  } finally {
    copy.drop()
  }
}

void test('AC-13: an open route warns on the default target, localhost', () =>
  withOpenRoute(async (root) => {
    const io = keep(root)
    assert.equal(await main(['build'], io), 0)
    const warnings = io.lines.filter((line) => line.startsWith('warning: entries/open.ts'))
    assert.deepEqual(warnings, [
      'warning: entries/open.ts: the http route /open to alpha is public: anyone on this machine may call it with no key',
    ])
  }))

void test('AC-13: an open route stops a build for production, naming the route', () =>
  withOpenRoute(async (root) => {
    const io = keep(root)
    assert.equal(await main(['build', '--target', 'production'], io), 1)
    assert.match(
      io.errors.join('\n'),
      /entries\/open.ts marks the http route \/open .public\(\).*this build is for production/,
    )
  }))

void test('FR-20: --target defaults to localhost and takes a name', () => {
  assert.deepEqual(buildFlagsOf([]), { json: false, target: 'localhost', image: false })
  assert.deepEqual(buildFlagsOf(['--target', 'production']), {
    json: false,
    target: 'production',
    image: false,
  })
})
