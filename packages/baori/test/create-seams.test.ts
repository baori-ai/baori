// @obligation AC-105
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createSeams } from '../src/cli/create/create-command.js'
import { sandboxSettingsWriter } from '../src/sandbox/writer.js'
import { scratch, seams } from './create/create-support.js'

void test('AC-105: the create tests pass the gate on a host with no sandbox tool, and the real seams still refuse there', async () => {
  const dir = scratch()
  const was = process.env.PATH
  try {
    await sandboxSettingsWriter().write(dir.root, ['claude-code'])
    process.env.PATH = ''
    assert.deepEqual(await seams().sandbox.check(dir.root), { ok: true })
    if (process.platform === 'win32') return
    const real = await createSeams().sandbox.check(dir.root)
    assert.equal(real.ok, false)
  } finally {
    if (was === undefined) delete process.env.PATH
    else process.env.PATH = was
    dir.drop()
  }
})
