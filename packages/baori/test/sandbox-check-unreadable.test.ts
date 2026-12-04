// @obligation AC-111
import assert from 'node:assert/strict'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import { CASES_DENY } from '../src/sandbox/host-settings.js'
import { gitRepo, keep } from './cli-support.js'
import { scratch } from './create/create-support.js'

void test('AC-111: baori sandbox:check names the file and the entries when the settings cannot be read, and does not throw', async () => {
  const dir = scratch()
  try {
    gitRepo(dir.root)
    writeFileSync(join(dir.root, 'baori.config.ts'), '')
    mkdirSync(join(dir.root, '.claude', 'settings.json'), { recursive: true })
    const io = keep(dir.root)
    assert.equal(await main(['sandbox:check'], io), 1)
    const said = io.errors.join('\n')
    assert.match(said, /\.claude\/settings\.json because it cannot be read/)
    assert.ok(said.includes(CASES_DENY[0] ?? ''))
  } finally {
    dir.drop()
  }
})
