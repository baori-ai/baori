import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, readFileSync, statSync, utimesSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { doctorCommand } from '../src/cli/doctor/doctor-command.js'
import { envExampleHeader } from '../src/connections/env-example.js'
import { main } from '../src/cli/main.js'
import type { Environment } from '../src/config.js'
import { copyOf, gitRepo, keep } from './cli-support.js'
import { connectionsFile } from './config-support.js'

const fixtures = fileURLToPath(new URL('./__fixtures__/', import.meta.url))
const FALLBACK = 'sentinel-fallback-value'
const FROM_DOTENV = 'sentinel-dotenv-value'
const FROM_PROCESS = 'sentinel-process-value'

const expectedExample =
  `${envExampleHeader}\n\n# config/app.ts\nAPP_REGION=\n\n# carrier, config/app.ts\n` +
  'CARRIER_AUTH=\n\n# carrier\nCARRIER_TOKEN=\n'

const read = (root: string, file: string): string => readFileSync(join(root, file), 'utf8')

async function inShop(config: string | undefined, body: (root: string) => Promise<void>) {
  const copy = copyOf('cli-shop')
  if (config !== undefined)
    cpSync(join(fixtures, config, 'config'), join(copy.root, 'config'), { recursive: true })
  writeFileSync(join(copy.root, '.gitignore'), '.baori/\n.env\n')
  writeFileSync(
    join(copy.root, '.env'),
    `CARRIER_TOKEN=${FROM_DOTENV}\nAPP_REGION=${FROM_DOTENV}\n`,
  )
  process.env.CARRIER_TOKEN = FROM_PROCESS
  try {
    await body(copy.root)
  } finally {
    Reflect.deleteProperty(process.env, 'CARRIER_TOKEN')
    copy.drop()
  }
}

async function built(root: string): Promise<void> {
  const io = keep(root)
  assert.equal(await main(['build'], io), 0, io.errors.join('\n'))
}

interface Carrier {
  readonly name: string
  readonly state: string
  readonly missing: readonly string[]
}

async function carrierOf(root: string, environment: Environment): Promise<Carrier | undefined> {
  const io = keep(root)
  await doctorCommand({ json: true, fakes: false }, io, environment)
  const report = JSON.parse(io.lines[0] ?? '') as { connections: Carrier[] }
  return report.connections.find(({ name }) => name === 'carrier')
}

const mainFile = new URL('../src/cli/main.ts', import.meta.url).href
const buildScript =
  `const { main } = await import(${JSON.stringify(mainFile)})\n` +
  'const io = { cwd: process.cwd(), out: () => {}, err: (line) => process.stderr.write(line) }\n' +
  "process.exit(await main(['build'], io))\n"

/** Builds in a fresh process, as the next baori build does, so no module of the last one is cached. */
const buildInChild = (root: string) =>
  spawnSync(process.execPath, ['--import', 'tsx', '--input-type=module', '-e', buildScript], {
    cwd: root,
    encoding: 'utf8',
  })

const outputs = (root: string): string[] =>
  ['.env.example', '.baori/connections.json', '.baori/config.d.ts'].map((file) => read(root, file))

void test('AC-1, AC-2: both config forms build the same files, with no env value or fallback', async () => {
  const seen: string[][] = []
  for (const config of ['config-shop', 'config-split']) {
    await inShop(config, async (root) => {
      await built(root)
      const first = outputs(root)
      assert.equal(first[0], expectedExample)
      for (const text of first) {
        for (const sentinel of [FALLBACK, FROM_DOTENV, FROM_PROCESS]) {
          assert.doesNotMatch(text, new RegExp(sentinel))
        }
      }
      await built(root)
      assert.deepEqual(outputs(root), first)
      seen.push(first)
    })
  }
  assert.deepEqual(seen[0], seen[1])
})

void test('AC-2: an unchanged .env.example is not rewritten, and a removed key and a hand line go', () =>
  inShop('config-shop', async (root) => {
    await built(root)
    const file = join(root, '.env.example')
    utimesSync(file, 1000, 1000)
    await built(root)
    assert.equal(statSync(file).mtimeMs, 1_000_000)
    writeFileSync(join(root, 'config/app.ts'), "export const region = 'eu'\n")
    writeFileSync(file, `${read(root, '.env.example')}# a hand note\nEXTRA=1\n`)
    await built(root)
    const text = read(root, '.env.example')
    assert.doesNotMatch(text, /APP_REGION|a hand note|EXTRA/)
    assert.match(text, /^# carrier\nCARRIER_AUTH=\n/m)
  }))

void test('AC-2: a project with no config/ gets only the generated line and no connection', () =>
  inShop(undefined, async (root) => {
    await built(root)
    assert.equal(read(root, '.env.example'), `${envExampleHeader}\n`)
    assert.deepEqual(JSON.parse(read(root, '.baori/connections.json')), {
      format: 1,
      connections: {},
    })
  }))

void test('AC-22: a .env that .gitignore does not list stops the build, and listing it passes', () =>
  inShop('config-shop', async (root) => {
    gitRepo(root)
    writeFileSync(join(root, '.gitignore'), '.baori/\n')
    const io = keep(root)
    assert.equal(await main(['build'], io), 1)
    assert.deepEqual(io.errors, [
      'The project .env is not ignored by git, so a secret in it could be committed. Add .env to ' +
        '.gitignore and build again.',
    ])
    writeFileSync(join(root, '.gitignore'), '.baori/\n/.env\n')
    await built(root)
  }))

void test('AC-31: config.d.ts declares shop, payments and their keys and holds no value', () =>
  inShop('config-shop', async (root) => {
    await built(root)
    const types = read(root, '.baori/config.d.ts')
    for (const name of ['"shop": "fakes"', '"payments": "fakes"', '"carrier": "http"']) {
      assert.ok(types.includes(name), name)
    }
    assert.ok(types.includes('"CARRIER_AUTH": "carrier" | "config/app.ts"'))
    assert.ok(types.includes("declare module 'baori'"))
    assert.doesNotMatch(types, /sentinel/)
  }))

void test('AC-25: a new env read shows in .env.example under its connection, and setting it turns doctor green', () =>
  inShop('config-shop', async (root) => {
    await built(root)
    assert.match(read(root, '.env.example'), /\n# carrier\nCARRIER_TOKEN=\n/)
    const carrier = (): Promise<Carrier | undefined> => carrierOf(root, {})
    assert.deepEqual(await carrier(), {
      name: 'carrier',
      driver: 'http',
      state: 'grey',
      granted: false,
      missing: ['CARRIER_AUTH not set'],
      fix: 'Set CARRIER_AUTH in .env or the environment, then run baori doctor again.',
    })
    writeFileSync(join(root, '.env'), 'CARRIER_AUTH=set-now\n')
    assert.equal((await carrier())?.state, 'green')
  }))

void test('AC-3: for a key config/ reads, the process environment wins over .env at doctor', () =>
  inShop('config-shop', async (root) => {
    await built(root)
    writeFileSync(join(root, '.env'), 'CARRIER_AUTH=from-file\n')
    const fromFile = await carrierOf(root, {})
    assert.equal(fromFile?.state, 'green')
    const emptied = await carrierOf(root, { CARRIER_AUTH: '' })
    assert.deepEqual(emptied?.missing, ['CARRIER_AUTH not set'])
    writeFileSync(join(root, '.env'), '')
    const fromProcess = await carrierOf(root, { CARRIER_AUTH: 'from-process' })
    assert.equal(fromProcess?.state, 'green')
  }))

void test('AC-17: a connections block in baori.config.ts stops the build, and after the move it passes', () =>
  inShop(undefined, async (root) => {
    const block = `{ shop: { driver: 'fakes' } }`
    writeFileSync(
      join(root, 'baori.config.ts'),
      `export const config = { namespace: 'com.acme', connections: ${block} }\n`,
    )
    const io = keep(root)
    assert.equal(await main(['build'], io), 1)
    assert.deepEqual(io.errors, [
      'baori.config.ts still holds a connections block, which now lives in its own file. Move ' +
        'each connection into config/connections.ts with defineConnections, and keep only the ' +
        'namespace and the memory retention in baori.config.ts.',
    ])
    writeFileSync(
      join(root, 'baori.config.ts'),
      "export const config = { namespace: 'com.acme' }\n",
    )
    mkdirSync(join(root, 'config'))
    writeFileSync(
      join(root, 'config/connections.ts'),
      connectionsFile(block).replace('BAORI', '../../../../src/index.js'),
    )
    const next = buildInChild(root)
    assert.equal(next.status, 0, next.stderr)
    assert.match(read(root, '.baori/connections.json'), /"shop"/)
  }))
