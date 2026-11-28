import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { pilotModules } from '../../src/index.js'

const read = (path: string): string =>
  readFileSync(fileURLToPath(new URL(path, import.meta.url)), 'utf8')

void test('AC-78: the pilot loads the Brain module and reaches only the built-in baori connection and signed webhooks', () => {
  assert.deepEqual([...pilotModules], ['@baori/brain'])
  assert.match(read('../../baori.config.ts'), /modules: \['@baori\/brain'\]/u)
  const drivers = [...read('../../config/connections.ts').matchAll(/driver: '([\w-]+)'/gu)].map(
    ([, driver]) => driver,
  )
  assert.deepEqual(drivers, ['baori', 'webhook', 'webhook'])
  assert.match(
    read('../../entries/brain.ts'),
    /scheduleBrain\(entry, \{ intake: Intake, watch: Watch, brief: Brief \}\)/u,
  )
})
