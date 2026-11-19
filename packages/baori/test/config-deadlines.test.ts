import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { deadlinesOf, defaultDeadlines } from '../src/compile/config/deadlines.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { defineConfig, type BaoriConfig } from '../src/index.js'
import { within } from './config-support.js'
import { compile, kindOf, refuses } from './__fixtures__/compile.js'

const catalog = readFileSync(
  join(import.meta.dirname, '../../../docs/modules/framework/error-catalog.md'),
  'utf8',
)

const configFile = (block: string): Record<string, string> => ({
  'app/.keep': '',
  'baori.config.ts': `export const config = { deadlines: ${block} }\n`,
})

const slowDeadline = async (config?: BaoriConfig): Promise<unknown> =>
  kindOf(
    await compile('flows/slow.ts', 'SlowDefault', config === undefined ? {} : { config }),
    'verifyIdentity',
    'tool',
  ).deadline

void test('AC-1: a project with no deadlines block reads exactly the B4 table', async () => {
  const table = {
    modelCallback: '30m',
    modelBatch: '24h',
    slowTool: '1h',
    webhook: '24h',
    approval: { within: '7d', remindAfter: '1d', remindAgainAfter: '3d', escalateAfter: '5d' },
  }
  assert.deepEqual(defaultDeadlines, table)
  assert.deepEqual(deadlinesOf(undefined), table)
  assert.deepEqual(deadlinesOf({}), table)
  const read = await within({ 'app/.keep': '' }, (root) => runConfig(root))
  assert.deepEqual(deadlinesOf(read.project), table)
})

void test('AC-1: deadlines.slowTool 2h changes only that key, and an approval key merges alone', async () => {
  const read = await within(configFile(`{ slowTool: '2h', approval: { within: '3d' } }`), (root) =>
    runConfig(root),
  )
  const merged = deadlinesOf(read.project)
  assert.deepEqual(merged, {
    ...defaultDeadlines,
    slowTool: '2h',
    approval: { ...defaultDeadlines.approval, within: '3d' },
  })
})

void test('AC-1: a deadline that is no duration is refused at build with config-bad-deadline, which the catalog lists', async () => {
  const message = await refuses(
    within(configFile(`{ slowTool: 'two hours' }`), (root) => runConfig(root)),
    'config-bad-deadline',
  )
  assert.match(message, /deadlines\.slowTool = "two hours", but a deadline is a duration/u)
  const nested = await refuses(
    within(configFile(`{ approval: { remindAgainAfter: 3 } }`), (root) => runConfig(root)),
    'config-bad-deadline',
  )
  assert.match(nested, /deadlines\.approval\.remindAgainAfter = 3/u)
  assert.throws(() => deadlinesOf({ deadlines: 'soon' } as unknown as BaoriConfig), /deadlines =/u)
  assert.throws(
    () => deadlinesOf({ deadlines: { approval: [] } } as unknown as BaoriConfig),
    /deadlines\.approval = \[\]/u,
  )
  assert.ok(catalog.includes('`config-bad-deadline`'))
})

void test('AC-1: defineConfig types the deadlines block', () => {
  const config = defineConfig({ deadlines: { slowTool: '2h', approval: { within: '3d' } } })
  assert.equal(config.deadlines?.approval?.within, '3d')
})

void test('AC-2: a slow tool line with no within takes deadlines.slowTool, 1h with none, and a within on the line wins', async () => {
  assert.equal(await slowDeadline({ deadlines: { slowTool: '2h' } }), '2h')
  assert.equal(await slowDeadline(), '1h')
  assert.equal(await slowDeadline({}), '1h')
  const minutes = await compile('flows/slow.ts', 'SlowMinutes', {
    config: { deadlines: { slowTool: '2h' } },
  })
  assert.equal(kindOf(minutes, 'verifyIdentity', 'tool').deadline, '30m')
})

void test('AC-3: changing the model and webhook deadlines leaves the compiled plan byte-identical', async () => {
  const plain = await compile('flows/slow.ts', 'SlowDefault', { config: {} })
  const changed = await compile('flows/slow.ts', 'SlowDefault', {
    config: { deadlines: { modelCallback: '5m', modelBatch: '2d', webhook: '1w' } },
  })
  assert.equal(changed.modelCallback, '5m')
  assert.equal(JSON.stringify({ ...changed, modelCallback: '30m' }), JSON.stringify(plain))
})
