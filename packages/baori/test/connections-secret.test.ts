import assert from 'node:assert/strict'
import { cpSync, existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { main } from '../src/cli/main.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { copyOf, keep } from './cli-support.js'
import { connectionsFile } from './config-support.js'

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

const LITERAL = 'sentinel-literal-value'

const plainSecrets = [
  ['token', `token: '${LITERAL}'`],
  ['headers.Authorization', `headers: { region: 'eu', Authorization: '${LITERAL}' }`],
] as const

for (const [setting, line] of plainSecrets) {
  void test(`AC-1: a plain ${setting} is a build error and reaches no compiled file`, async () => {
    const copy = copyOf('cli-shop')
    mkdirSync(join(copy.root, 'config'))
    writeFileSync(join(copy.root, '.gitignore'), '.baori/\n.env\n')
    writeFileSync(
      join(copy.root, 'config/connections.ts'),
      connectionsFile(
        `{ carrier: { driver: 'http', hosts: ['api.carrier.example'], ${line} } }`,
      ).replace('BAORI', '../../../../src/index.js'),
    )
    try {
      const io = keep(copy.root)
      assert.equal(await main(['build'], io), 1)
      const said = io.errors.join('\n')
      assert.match(said, /Connection carrier in config\/connections\.ts/)
      assert.match(said, new RegExp(`secret setting ${setting} as a plain value`))
      assert.doesNotMatch(said, new RegExp(LITERAL))
      assert.equal(existsSync(join(copy.root, '.baori/connections.json')), false)
    } finally {
      copy.drop()
    }
  })
}
