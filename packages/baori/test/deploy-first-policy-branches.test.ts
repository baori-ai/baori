import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Entries } from '@baori/contract'

import type { DeployFlags } from '../src/cli/deploy/deploy-flags.js'
import { builtEntries, waysBlock } from '../src/cli/entries/ways-block.js'
import { waysTable } from '../src/cli/entries/table.js'
import { viewBundle } from '../src/cli/dev/view-bundle.js'
import { runLines, outsideLabel } from '../src/logs/format.js'
import { dropMade, firstPolicyOf } from '../src/cli/deploy/first-policy.js'
import { fakePresence, project, seen, seedPolicy } from './ship/first-policy-support.js'

// @obligation AC-20 AC-21

const flagsOf = (extra: Partial<DeployFlags>): DeployFlags => ({
  target: 'server',
  environment: 'production',
  estimate: false,
  ...extra,
})

const environmentsOf = (root: string): string[] =>
  Object.keys(
    (
      JSON.parse(readFileSync(join(root, '.baori/trust/trust-policy.json'), 'utf8')) as {
        environments: Record<string, unknown>
      }
    ).environments,
  )

void test('AC-21: a first policy with no --presence-key is refused in one sentence naming the flag', async () => {
  const p = project()
  try {
    await assert.rejects(
      firstPolicyOf(flagsOf({}), p.io, fakePresence(seen())),
      /baori deploy needs --presence-key for the first trust policy/u,
    )
    assert.ok(!existsSync(join(p.root, '.baori/trust/trust-policy.json')))
  } finally {
    p.drop()
  }
})

void test('AC-21: a --presence-key file that is not there is refused as unreadable', async () => {
  const p = project()
  try {
    await assert.rejects(
      firstPolicyOf(
        flagsOf({ presenceKey: join(p.root, 'absent.pub') }),
        p.io,
        fakePresence(seen()),
      ),
      /--presence-key cannot be read/u,
    )
  } finally {
    p.drop()
  }
})

void test('AC-21: a --presence-key file that holds no public key is refused and nothing is kept', async () => {
  const p = project()
  try {
    const junk = join(p.root, 'junk.pub')
    writeFileSync(junk, 'not a key at all')
    await assert.rejects(
      firstPolicyOf(flagsOf({ presenceKey: junk }), p.io, fakePresence(seen())),
      /--presence-key is not a public key file/u,
    )
    assert.ok(!existsSync(join(p.root, '.baori/trust/trust-policy.json')))
  } finally {
    p.drop()
  }
})

void test('AC-21: a DER presence key is accepted and a production deploy starts the policy with the test environment', async () => {
  const p = project()
  try {
    const der = join(p.root, 'presence.der')
    writeFileSync(
      der,
      generateKeyPairSync('ec', { namedCurve: 'prime256v1' }).publicKey.export({
        type: 'spki',
        format: 'der',
      }),
    )
    const made = await firstPolicyOf(flagsOf({ presenceKey: der }), p.io, fakePresence(seen()))
    assert.equal(made.made, true)
    assert.deepEqual(environmentsOf(p.root), ['test'])
  } finally {
    p.drop()
  }
})

void test('AC-21: a staging deploy keeps its own environment name in the policy', async () => {
  const p = project()
  try {
    await firstPolicyOf(
      flagsOf({ presenceKey: p.keyFile, environment: 'staging' }),
      p.io,
      fakePresence(seen()),
    )
    assert.deepEqual(environmentsOf(p.root), ['staging'])
  } finally {
    p.drop()
  }
})

void test('AC-21: plan limits go into the made policy and a rerun holds the same policy with those limits', async () => {
  const p = project()
  try {
    const limits = { maxEnvironments: 3, maxRunsPerDay: 50 }
    const made = await firstPolicyOf(
      flagsOf({ presenceKey: p.keyFile, limits }),
      p.io,
      fakePresence(seen()),
    )
    assert.deepEqual(made.limits, limits)
    const held = await firstPolicyOf(flagsOf({}), p.io, {})
    assert.equal(held.made, false)
    assert.equal(held.digest, made.digest)
    assert.deepEqual(held.limits, limits)
  } finally {
    p.drop()
  }
})

void test('AC-21: held limits with no runs per day carry only the environment count', async () => {
  const p = project()
  try {
    const limits = { maxEnvironments: 2 }
    await firstPolicyOf(flagsOf({ presenceKey: p.keyFile, limits }), p.io, fakePresence(seen()))
    const held = await firstPolicyOf(flagsOf({}), p.io, {})
    assert.deepEqual(held.limits, limits)
  } finally {
    p.drop()
  }
})

void test('AC-21: a held policy that carries no limits gives a policy with no limits', async () => {
  const p = project()
  try {
    await seedPolicy(p.root)
    const held = await firstPolicyOf(flagsOf({}), p.io, {})
    assert.equal(held.made, false)
    assert.equal(held.limits, undefined)
  } finally {
    p.drop()
  }
})

void test('AC-21: a first policy made with the real clock and randomness signs once and keeps both files', async () => {
  const p = project()
  try {
    const saw = seen()
    const { presence } = fakePresence(saw)
    const made = await firstPolicyOf(flagsOf({ presenceKey: p.keyFile }), p.io, { presence })
    assert.equal(made.made, true)
    assert.equal(saw.signs.count, 1)
    assert.ok(existsSync(join(p.root, '.baori/trust/trust-policy.sigstore.json')))
  } finally {
    p.drop()
  }
})

void test('AC-21: taking back a made policy removes both kept files and is safe to repeat', async () => {
  const p = project()
  try {
    await firstPolicyOf(flagsOf({ presenceKey: p.keyFile }), p.io, fakePresence(seen()))
    await dropMade(p.root)
    await dropMade(p.root)
    assert.ok(!existsSync(join(p.root, '.baori/trust/trust-policy.json')))
    assert.ok(!existsSync(join(p.root, '.baori/trust/trust-policy.sigstore.json')))
  } finally {
    p.drop()
  }
})

const entriesExample = join(import.meta.dirname, '../../contract/examples/entries/entries.json')

void test('AC-21: the ways-in table shows each route with its auth, module and rate limit words', () => {
  const route = { kind: 'http', address: '/refund', agent: 'refund' }
  const entries = {
    entries: 1,
    routes: [
      { ...route, auth: { kind: 'signature', connection: 'zendesk' }, public: false },
      { ...route, auth: { kind: 'signature' }, public: false },
      { ...route, auth: { kind: 'key' }, public: true },
      { ...route, auth: { kind: 'key' }, public: false },
      { ...route, auth: { kind: 'key', scope: 'prod' }, public: false, module: 'support' },
      { ...route, auth: { kind: 'key' }, public: false, rateLimit: { count: 5, per: 'minute' } },
      {
        ...route,
        auth: { kind: 'key' },
        public: false,
        rateLimit: { count: 5, per: 'minute', burst: 9 },
      },
    ],
  } as unknown as Entries
  const text = waysTable(entries).join('\n')
  for (const part of [
    'signed by zendesk',
    'signed by ',
    'none, this machine only',
    'api-key prod:*',
    'support',
    '5/minute burst 9',
  ])
    assert.ok(text.includes(part), part)
  assert.match(text, /api-key {2}/u)
  assert.match(text, /5\/minute$/mu)
})

void test('AC-21: the ways-in block says nothing is reachable when no agent has a route', () => {
  assert.match(
    waysBlock({ entries: 1, routes: [] }).join('\n'),
    /Nothing is reachable from outside/u,
  )
})

void test('AC-21: built entries are read from the last build, and a missing, broken or invalid file routes nothing', () => {
  const p = project()
  try {
    assert.deepEqual(builtEntries(p.root), { entries: 1, routes: [] })
    mkdirSync(join(p.root, '.baori'), { recursive: true })
    writeFileSync(join(p.root, '.baori/entries.json'), '{broken')
    assert.deepEqual(builtEntries(p.root), { entries: 1, routes: [] })
    writeFileSync(join(p.root, '.baori/entries.json'), '{"entries":1}')
    assert.deepEqual(builtEntries(p.root), { entries: 1, routes: [] })
    writeFileSync(join(p.root, '.baori/entries.json'), readFileSync(entriesExample, 'utf8'))
    assert.ok(builtEntries(p.root).routes.length > 0)
    assert.match(waysBlock(builtEntries(p.root))[0] ?? '', /^Ways in:/u)
  } finally {
    p.drop()
  }
})

void test('AC-21: the view bundle folder is the folder of its index page, or none when it cannot be resolved', () => {
  assert.equal(
    viewBundle(() => 'file:///views/static/index.html'),
    '/views/static',
  )
  assert.equal(
    viewBundle(() => {
      throw new Error('not built')
    }),
    undefined,
  )
})

void test('AC-21: run lines say no runs, each step with its trace, and keep outside text on its own labelled line', () => {
  assert.deepEqual(runLines([]), ['No runs in the last 7 days.'])
  const lines = runLines([
    {
      run_id: 'R1',
      environment: 'production',
      started_at: '2026-11-27T10:00:00Z',
      steps: [
        { index: 1, step: 'look-up', code: 'ok', trace_id: 'T1', recorded_at: 'then' },
        {
          index: 2,
          step: 'ask',
          code: 'ok',
          trace_id: 'T2',
          recorded_at: 'later',
          answer: { text: 'line one\nline two' },
        },
      ],
    },
  ] as unknown as Parameters<typeof runLines>[0])
  assert.equal(lines.length, 4)
  assert.equal(lines[3], `     ${outsideLabel}: "line one line two"`)
})
