import assert from 'node:assert/strict'
import {
  chmodSync,
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { Plan } from '@baori/contract'

import { guardArgs } from '../src/cli/dev/guard-args.js'
import { goLive, liveSpawn, liveStart } from '../src/cli/dev/live.js'
import { printLiveTools } from '../src/cli/doctor/doctor-tools.js'
import { devLiveOf } from '../src/cli/parse-flags.js'
import { registerDrivers } from '../src/connections/drivers.js'
import { connectionHosts } from '../src/connections/hosts.js'
import { asDriver, modelDrivers } from '../src/models/registry.js'
import { keep } from './cli-support.js'
import {
  addLocalDriver,
  compatibleDriver,
  localConnections,
  modelConnections,
  refundPlan,
  shopRoot,
  START_LOCAL,
} from './model-support.js'

const SENTINEL = 'sk-ant-SENTINEL-dev-live'
const contract = fileURLToPath(new URL('../../contract/examples/', import.meta.url))

function builtRoot(): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-live-'))
  mkdirSync(join(root, '.baori', 'plans'), { recursive: true })
  cpSync(join(contract, 'models', 'models.json'), join(root, '.baori', 'models.json'))
  cpSync(join(contract, 'refund', 'plan.json'), join(root, '.baori', 'plans', 'refund.json'))
  writeFileSync(join(root, '.baori', 'connections.json'), JSON.stringify(modelConnections))
  return root
}

function inBuilt(body: (root: string, plans: readonly Plan[]) => void): void {
  registerDrivers(modelDrivers(shopRoot).map(asDriver))
  const root = builtRoot()
  try {
    body(root, [refundPlan()])
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

const start = {
  binary: 'guard',
  port: 0,
  plans: 'p',
  entries: 'e',
  keys: 'k',
  connections: 'c',
  tools: 't',
  store: 's',
  storeConfig: 'sc',
  worker: 'w',
  onLog: (): void => undefined,
}

void test('AC-18: without --live the guard starts with the same arguments and environment', () => {
  assert.equal(devLiveOf([]), false)
  assert.equal(devLiveOf(['--live']), true)
  assert.deepEqual(guardArgs(start, liveSpawn(undefined).flags), [
    ...['serve', '--mode', 'fakes', '--addr', '127.0.0.1:0', '--dev'],
    ...[
      '--plans',
      'p',
      '--entries',
      'e',
      '--keys',
      'k',
      '--connections',
      'c',
      '--tools',
      't',
      '--worker',
      'w',
      '--store',
      's',
      '--store-config',
      'sc',
    ],
  ])
  assert.deepEqual(liveSpawn(undefined).options, {})
})

void test('AC-16: a grey model connection stops dev --live naming it and its key', () => {
  inBuilt((root, plans) => {
    assert.throws(
      () => liveStart(root, { plans }, {}),
      (error: Error & { code?: string }) =>
        error.code === 'dev-live-grey' &&
        error.message.includes('anthropic (ANTHROPIC_API_KEY not set)') &&
        error.message.includes('Nothing was started'),
    )
  })
})

void test('AC-67: a local model with no address stops dev --live with how to start its server, and no word of a test key', () => {
  inBuilt((root, plans) => {
    addLocalDriver(root)
    const file = join(root, '.baori', 'models.json')
    const models = readFileSync(file, 'utf8').replace(
      /"(driver|connection)": "\w+"/gu,
      '"$1": "local"',
    )
    writeFileSync(file, models)
    writeFileSync(join(root, '.baori', 'connections.json'), JSON.stringify(localConnections))
    assert.throws(
      () => liveStart(root, { plans }, {}),
      (error: Error) =>
        error.message.includes('model local (LOCAL_MODEL_URL not set)') &&
        error.message.includes(START_LOCAL) &&
        !/\bkeys?\b/u.test(error.message),
    )
  })
})

void test('AC-17: a green start names each live model in order, the run budget and fakes tools', () => {
  inBuilt((root, plans) => {
    const live = liveStart(root, { plans }, { ANTHROPIC_API_KEY: SENTINEL })
    assert.deepEqual(live.lines, [
      'Models are live: AI steps spend real tokens. Tools stay on fakes.',
      '  cheap: anthropic:claude-haiku-4-5',
      '  strong: anthropic:claude-sonnet-4-5, then anthropic:claude-haiku-4-5',
      'Run budgets:',
      '  refund: 0.05 EUR per run',
    ])
    assert.ok(live.flags.includes('--models-live'))
    assert.ok(guardArgs(start, live.flags).includes('--models-live'))
    assert.equal(liveSpawn(live).options.env?.ANTHROPIC_API_KEY, SENTINEL)
  })
})

void test('AC-3: dev --live hands the key to the guard alone and drops it from this process', () => {
  inBuilt((root, plans) => {
    process.env.ANTHROPIC_API_KEY = SENTINEL
    const io = keep(root)
    try {
      const live = goLive(root, { plans }, io)
      assert.equal(live.keys.ANTHROPIC_API_KEY, SENTINEL)
      assert.equal(process.env.ANTHROPIC_API_KEY, undefined)
      assert.ok(io.lines.length > 0)
      assert.ok(!io.lines.join('\n').includes(SENTINEL))
    } finally {
      Reflect.deleteProperty(process.env, 'ANTHROPIC_API_KEY')
    }
  })
})

void test('dev --live with no models file says to add config/models.ts', () => {
  inBuilt((root, plans) => {
    rmSync(join(root, '.baori', 'models.json'))
    assert.throws(() => liveStart(root, { plans }, {}), /Add config\/models\.ts/u)
    writeFileSync(join(root, '.baori', 'models.json'), '{"format":2}')
    assert.throws(() => liveStart(root, { plans }, {}), /Add config\/models\.ts/u)
  })
})

void test('AC-37: with the setting absent dev --live keeps the guard on fakes for every tool', () => {
  inBuilt((root, plans) => {
    const live = liveStart(root, { plans }, { ANTHROPIC_API_KEY: SENTINEL })
    assert.equal(live.flags.includes('--mode'), false)
    assert.equal(live.tools, undefined)
    assert.equal(live.lines[0], 'Models are live: AI steps spend real tokens. Tools stay on fakes.')
  })
})

void test('AC-38: with dev.liveTools on, dev --live starts the guard live for the granted tools', () => {
  inBuilt((root, plans) => {
    const live = liveStart(root, { plans, liveTools: true }, { ANTHROPIC_API_KEY: SENTINEL })
    assert.deepEqual(live.flags.slice(-2), ['--mode', 'live'])
    assert.ok(guardArgs(start, live.flags).includes('live'))
    assert.ok(Array.isArray(live.tools))
    assert.match(live.lines[0] ?? '', /^Models and tools are live: .* through the fence/u)
  })
})

void test('AC-39: dev --live prints the guard answer for each granted tool at start', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-live-tools-'))
  try {
    const binary = join(root, 'guard')
    const answer = {
      tools: [
        { tool: 'desk/read', live: true, hosts: ['api.desk.example'] },
        { tool: 'desk/upload', live: false, refused: 'its body is multipart/form-data' },
        { tool: 'other/read', live: true, hosts: ['b.example'] },
      ],
    }
    writeFileSync(binary, `#!/bin/sh\necho '${JSON.stringify(answer)}'\n`)
    chmodSync(binary, 0o755)
    const io = keep(root)
    printLiveTools(io, binary, { root, granted: ['desk'] })
    assert.deepEqual(io.lines, [
      'Tools, as the guard calls them in a live run:',
      '● live-callable  desk/read (reaches api.desk.example)',
      '○ not live-callable  desk/upload: its body is multipart/form-data',
    ])
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-82
void test('AC-82: baori dev starts the guard with --dev, the one place Momo runs without a licence grant', () => {
  assert.ok(guardArgs(start, liveSpawn(undefined).flags).includes('--dev'))
  assert.equal(guardArgs(start, []).filter((arg) => arg === '--dev').length, 1)
})

// @obligation AC-14
void test('AC-14: a compatible model at an address the guard refuses is refused by the build, in the same words', () => {
  const hosts = (url: string) =>
    connectionHosts(
      { file: 'config/connections.ts', connection: 'own' },
      asDriver(compatibleDriver()),
      {
        hosts: undefined,
        settings: { url },
      },
    )
  for (const url of [
    'http://localhost:1234/v1',
    'https://127.0.0.1/v1',
    'https://[::1]/v1',
    'http://models.example/v1',
  ])
    assert.throws(
      () => hosts(url),
      (error: Error) =>
        error.message ===
        `Connection own in config/connections.ts cannot be used: the model service address "${url}" must be https on a host off this machine, with no user or password in it; a model on this machine is the local driver's.`,
      url,
    )
  assert.throws(
    () => hosts('https://ann:pw@models.example/v1'),
    (error: Error) => !error.message.includes('pw'),
  )
  assert.deepEqual(hosts('https://models.example/v1'), ['models.example'])
  const guard = readFileSync(
    new URL('../../../runtime/internal/models/compatible/client.go', import.meta.url),
    'utf8',
  )
  for (const words of [
    'must be https on a host off this machine, with no user ',
    "a model on this machine is the local driver's",
  ])
    assert.ok(guard.includes(words), words)
})
