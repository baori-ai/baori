import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { intoPackage, packageFlag, withPackage } from '../src/cli/connections/into-package.js'
import { keep } from './cli-support.js'
import { within } from './config-support.js'
import { packagesFolder } from './connectors/suite-support.js'

const shipped = (file: string): string =>
  readFileSync(join(packagesFolder, 'mcp-tracker', file), 'utf8')
const pinOf = (connection: string): string =>
  shipped('pinned.json').replace('"connection": "tracker"', `"connection": "${connection}"`)
const answersOf = (connection: string): string =>
  shipped('answers.json').replace('"connection": "tracker"', `"connection": "${connection}"`)

void test('AC-2: --package is taken out of the arguments, and needs a folder', () => {
  assert.deepEqual(packageFlag(['issues', '--package', 'pkg']), { args: ['issues'], folder: 'pkg' })
  assert.deepEqual(packageFlag(['issues']), { args: ['issues'] })
  assert.throws(() => packageFlag(['issues', '--package']), /--package needs a folder/u)
})

void test('AC-2: the pin and answers of a connection go into the package under its driver', () =>
  within(
    {
      '.baori/pinned/issues.json': pinOf('issues'),
      '.baori/pinned/issues.answers.json': answersOf('issues'),
      'pkg/package.json': shipped('package.json'),
    },
    async (root) => {
      const io = keep(root)
      const code = await withPackage(['issues', '--package', 'pkg'], io, () => Promise.resolve(0))
      assert.equal(code, 0)
      assert.equal(io.lines.length, 2)
      const pin = JSON.parse(readFileSync(join(root, 'pkg/pinned.json'), 'utf8')) as {
        connection: string
        read?: unknown
      }
      assert.equal(pin.connection, 'tracker')
      assert.equal(pin.read, undefined)
      assert.match(readFileSync(join(root, 'pkg/answers.json'), 'utf8'), /"connection": "tracker"/u)
      assert.deepEqual(intoPackage(root, 'other', join(root, 'pkg')), [])
      assert.equal(await withPackage(['issues'], io, () => Promise.resolve(1)), 1)
      assert.throws(() => intoPackage(root, 'issues', root), /names no MCP server/u)
    },
  ))
