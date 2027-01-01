// @obligation AC-301
// @obligation AC-302
// @obligation AC-303
// @obligation AC-304
// @obligation AC-305
// @obligation AC-306
// @obligation AC-307
import assert from 'node:assert/strict'
import { chmodSync, cpSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { Plan } from '@baori/contract'

import { bannerOf, exampleApprover } from '../src/cli/dev/banner.js'
import { devCommand } from '../src/cli/dev-command.js'
import { liveStart } from '../src/cli/dev/live.js'
import { registerDrivers } from '../src/connections/drivers.js'
import { asDriver, modelDrivers } from '../src/models/registry.js'
import { startGuardProcess } from '../src/cli/guard-process.js'
import { BuildError } from '../src/index.js'
import { shopRoot } from './model-support.js'
import { copyOf, keep } from './cli-support.js'
import { chatBlock, installedFiles } from './connectors/package-support.js'

const HELP = 'Open the vendor dashboard, then Developers, then API keys, and copy a test key.'
const contract = fileURLToPath(new URL('../../contract/examples/', import.meta.url))

const connections = {
  format: 1,
  connections: {
    anthropic: {
      driver: 'anthropic',
      settings: {},
      env: [{ setting: 'key', key: 'ANTHROPIC_API_KEY', fallback: false }],
    },
    desk: {
      driver: 'chat',
      settings: {},
      env: [{ setting: 'key', key: 'CHAT_KEY', fallback: false }],
      hosts: ['api.example'],
    },
  },
}

/** A built project: a model connection no plan grants, a tool connection a plan grants, and the chat package's help. */
function project(): { root: string; drop: () => void } {
  registerDrivers(modelDrivers(shopRoot).map(asDriver))
  const root = mkdtempSync(join(tmpdir(), 'baori-docker-dev-'))
  const files = installedFiles({
    '@acme/baori-connector-chat': { ...chatBlock(), test_key_help: HELP },
  })
  for (const [name, body] of Object.entries(files)) {
    mkdirSync(join(root, name, '..'), { recursive: true })
    writeFileSync(join(root, name), body)
  }
  mkdirSync(join(root, '.baori/plans'), { recursive: true })
  cpSync(join(contract, 'models', 'models.json'), join(root, '.baori/models.json'))
  writeFileSync(join(root, '.baori/connections.json'), JSON.stringify(connections))
  const plan = {
    plan: 1,
    agent: 'a',
    version: '1.0.0',
    connections: ['desk:read'],
    steps: [{ id: 's', kind: 'tool', tool: 'x', access: 'read' }],
  }
  writeFileSync(join(root, '.baori/plans/a.json'), JSON.stringify(plan))
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

const refusal = (work: () => unknown): string => {
  try {
    work()
  } catch (error) {
    assert.ok(error instanceof BuildError)
    return error.message
  }
  return assert.fail('dev --live did not refuse')
}

void test('AC-301: a model connection no plan grants is checked before the guard starts, and its key handed over', () => {
  const { root, drop } = project()
  try {
    assert.match(
      refusal(() => liveStart(root, { plans: [] }, { CHAT_KEY: 'k' })),
      /model anthropic/u,
    )
    const live = liveStart(root, { plans: [] }, { ANTHROPIC_API_KEY: 'sk-test' })
    assert.equal(live.keys.ANTHROPIC_API_KEY, 'sk-test')
  } finally {
    drop()
  }
})

void test('AC-302: the refusal says every connection, labels each row model or tool, and ends with Nothing was started.', () => {
  const { root, drop } = project()
  try {
    const said = refusal(() => liveStart(root, { plans: [], liveTools: true }, {}))
    assert.match(said, /needs every connection it uses live green/u)
    assert.match(said, /model anthropic \(ANTHROPIC_API_KEY not set\)/u)
    assert.match(said, /tool desk \(CHAT_KEY not set\)/u)
    assert.match(said, /Set the keys/u)
    assert.ok(said.endsWith('Nothing was started.'))
  } finally {
    drop()
  }
})

void test('AC-304: each grey connection with a test_key_help line is named with it', () => {
  const { root, drop } = project()
  try {
    const said = refusal(() => liveStart(root, { plans: [], liveTools: true }, {}))
    assert.ok(said.includes(`desk: ${HELP}`), said)
  } finally {
    drop()
  }
})

void test('AC-303: dev --live prints the doctor rows in live mode, with no fakes heading, before it refuses', async () => {
  const copy = copyOf('cli-shop')
  try {
    mkdirSync(join(copy.root, 'config'), { recursive: true })
    writeFileSync(
      join(copy.root, 'config/connections.ts'),
      "import { defineConnections } from '../../../../src/index.js'\n\nexport const c = defineConnections({ desk: { driver: 'http', hosts: ['api.hubapi.com'] } })\n",
    )
    const io = keep(copy.root)
    await assert.rejects(
      devCommand({ port: 0, live: true }, io, { buildGuard: () => Promise.resolve('unused') }),
      BuildError,
    )
    const out = io.lines.join('\n')
    assert.ok(out.includes('Connections, judged for live mode:'), out)
    assert.ok(!out.includes('for information only: this runs on fakes'), out)
  } finally {
    copy.drop()
  }
})

const agents = [{ name: 'refund', module: 'support' }]
const start = { agent: 'refund' }
const noRoutes = { entries: 1 as const, routes: [] }
const guardUrl = 'http://127.0.0.1:4000'

void test('AC-305: live tools name an operator key and never a real key; models-only keeps the dev key', () => {
  const live = bannerOf({ agents, guardUrl, start, entries: noRoutes, liveTools: true }).split('\n')
  assert.ok(
    live.some((line) => line.startsWith('Operator key:') && line.includes('baori key:create')),
  )
  assert.ok(!live.some((line) => line.includes('DEV_KEY')))
  assert.ok(live.some((line) => line.includes('authorization: Bearer <operator key>')))
})

void test('AC-305: models-only live keeps the dev key line', () => {
  const block = bannerOf({ agents, guardUrl, start, entries: noRoutes, liveTools: false })
  assert.ok(block.includes('Dev key: DEV_KEY is in use'))
  assert.ok(block.includes('authorization: Bearer DEV_KEY'))
})

void test('AC-306: the answer example uses the first approver, else a pointer to config/approvers.ts, and says config edits apply once saved', () => {
  const named = bannerOf({ agents, guardUrl, start, entries: noRoutes, approver: 'maya' })
  assert.ok(named.includes('"by":"maya"'))
  const none = bannerOf({ agents, guardUrl, start, entries: noRoutes })
  assert.ok(none.includes('<an approver named in config/approvers.ts>'))
  assert.ok(none.includes('Edits to baori.config.ts, config/ or entries/ apply once saved.'))
  const { root, drop } = project()
  try {
    assert.equal(exampleApprover(root, []), undefined)
    writeFileSync(
      join(root, '.baori/approvers.json'),
      JSON.stringify({ format: 1, people: { sara: {}, maya: {} } }),
    )
    assert.equal(exampleApprover(root, []), 'sara')
  } finally {
    drop()
  }
})

void test('AC-16: an approver outside a gate the agents hold is never named; the command holds <approver> and says where names come from', () => {
  const { root, drop } = project()
  const gate = (approvers: string[]) =>
    ({ steps: [{ id: 'g', kind: 'approval', approvers }] }) as unknown as Plan
  try {
    writeFileSync(
      join(root, '.baori/approvers.json'),
      JSON.stringify({
        format: 1,
        people: { maya: { roles: ['finance'] }, sara: { roles: ['support-lead'] } },
      }),
    )
    assert.equal(exampleApprover(root, [gate(['finance'])]), 'maya')
    assert.equal(exampleApprover(root, [gate(['maya'])]), 'maya')
    assert.equal(exampleApprover(root, []), 'maya')
    const approver = exampleApprover(root, [gate(['finance']), gate(['support-lead'])])
    const block = bannerOf({ agents, guardUrl, start, entries: noRoutes, approver })
    assert.ok(block.includes('"by":"<approver>"'), block)
    assert.ok(block.includes('Use a name the approval lists in its open slots.'), block)
    assert.doesNotMatch(block, /maya|sara/u)
    const fits = bannerOf({ agents, guardUrl, start, entries: noRoutes, approver: 'maya' })
    assert.doesNotMatch(fits, /open slots/u)
  } finally {
    drop()
  }
})

const refused = 'a delivery declaration is refused: the secret ERP_HOOK_SECRET is not set'

function refusingGuard(folder: string): string {
  const file = join(folder, 'guard')
  writeFileSync(
    file,
    '#!/bin/sh\necho \'time=2026-12-03T22:28:39+01:00 level=INFO msg="the guard keeps its runs"\' >&2\n' +
      `echo "guard: ${refused}" >&2\nexit 1\n`,
  )
  chmodSync(file, 0o755)
  return file
}

void test('AC-307: dev prints the guard line with one guard: prefix', async () => {
  const copy = copyOf('cli-shop')
  const folder = mkdtempSync(join(tmpdir(), 'baori-docker-dev-guard-'))
  try {
    const io = keep(copy.root)
    const binary = refusingGuard(folder)
    await assert.rejects(devCommand({ port: 0 }, io, { buildGuard: () => Promise.resolve(binary) }))
    assert.ok(io.lines.includes(`guard: ${refused}`), io.lines.join('\n'))
    assert.ok(!io.lines.some((line) => line.includes('guard: guard:')))
  } finally {
    rmSync(folder, { recursive: true, force: true })
    copy.drop()
  }
})

void test('AC-307: a guard that refuses to start reports its last non-log line once, with no guard: prefix of its own', async () => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-docker-dev-guard-'))
  try {
    const file = refusingGuard(folder)
    const logs: string[] = []
    const files = {
      binary: file,
      port: 0,
      plans: '/p',
      entries: '/e',
      keys: '/k',
      connections: '/c',
      tools: '/t',
      store: '/s',
      storeConfig: '/sc',
      worker: 'http://w',
      onLog: (line: string) => logs.push(line),
    }
    await assert.rejects(startGuardProcess(files), (error: unknown) => {
      assert.ok(error instanceof BuildError)
      assert.equal(
        error.message,
        'The guard stopped before it was serving: a delivery declaration is refused: the secret ERP_HOOK_SECRET is not set. Fix that, then run the command again.',
      )
      return true
    })
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})
