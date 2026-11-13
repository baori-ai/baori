import assert from 'node:assert/strict'
import { cpSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { Plan } from '@baori/contract'

import { guardArgs } from '../src/cli/dev/guard-args.js'
import { goLive, liveSpawn, liveStart } from '../src/cli/dev/live.js'
import { devLiveOf } from '../src/cli/parse-flags.js'
import { registerDrivers } from '../src/connections/drivers.js'
import { asDriver, modelDrivers } from '../src/models/registry.js'
import { keep } from './cli-support.js'
import { modelConnections, refundPlan, shopRoot } from './model-support.js'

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
    ...['serve', '--mode', 'fakes', '--addr', '127.0.0.1:0'],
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
      () => liveStart(root, plans, {}),
      (error: Error & { code?: string }) =>
        error.code === 'dev-live-grey' &&
        error.message.includes('anthropic (ANTHROPIC_API_KEY not set)') &&
        error.message.includes('Nothing was started'),
    )
  })
})

void test('AC-17: a green start names each live model in order, the run budget and fakes tools', () => {
  inBuilt((root, plans) => {
    const live = liveStart(root, plans, { ANTHROPIC_API_KEY: SENTINEL })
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
      const live = goLive(root, plans, io)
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
    assert.throws(() => liveStart(root, plans, {}), /Add config\/models\.ts/u)
    writeFileSync(join(root, '.baori', 'models.json'), '{"format":2}')
    assert.throws(() => liveStart(root, plans, {}), /Add config\/models\.ts/u)
  })
})
