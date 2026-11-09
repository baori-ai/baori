import assert from 'node:assert/strict'
import { cpSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { runConfig } from '../src/compile/config/run-config.js'

const fixtures = fileURLToPath(new URL('./__fixtures__/', import.meta.url))
const FALLBACK = 'sentinel-fallback-value'
const FROM_DOTENV = 'sentinel-dotenv-value'
const FROM_PROCESS = 'sentinel-process-value'

async function compiledText(fixture: string): Promise<string> {
  const root = mkdtempSync(join(fixtures, 'tmp-'))
  cpSync(join(fixtures, fixture), root, { recursive: true })
  writeFileSync(join(root, '.env'), `CARRIER_TOKEN=${FROM_DOTENV}\nCARRIER_AUTH=${FROM_DOTENV}\n`)
  process.env.CARRIER_TOKEN = FROM_PROCESS
  try {
    return JSON.stringify(await runConfig(root))
  } finally {
    Reflect.deleteProperty(process.env, 'CARRIER_TOKEN')
    rmSync(root, { recursive: true, force: true })
  }
}

for (const fixture of ['config-shop', 'config-split']) {
  void test(`AC-1: no env value or fallback reaches the compiled config, in ${fixture}`, async () => {
    const text = await compiledText(fixture)
    assert.match(text, /CARRIER_TOKEN/)
    for (const sentinel of [FALLBACK, FROM_DOTENV, FROM_PROCESS]) {
      assert.doesNotMatch(text, new RegExp(sentinel))
    }
  })
}
