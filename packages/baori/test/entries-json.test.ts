import assert from 'node:assert/strict'
import { readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkEntries } from '@baori/contract'

import { buildProject } from '../src/cli/build/build-project.js'
import {
  checkedEntries,
  compileEntries,
  entriesText,
} from '../src/compile/entries/compile-entries.js'
import { readEntries } from '../src/compile/entries/run-entries.js'
import { BuildError } from '../src/index.js'
import { loadProject } from '../src/project/load-project.js'
import { rootOf } from './__fixtures__/compile.js'
import { copyOf } from './cli-support.js'

const entriesIn = (root: string): string =>
  readFileSync(join(root, '.baori', 'entries.json'), 'utf8')

const recreate = (root: string, names: readonly string[]): void => {
  const texts = names.map((name) => readFileSync(join(root, 'entries', name), 'utf8'))
  for (const name of names) rmSync(join(root, 'entries', name))
  names.forEach((name, index) => {
    writeFileSync(join(root, 'entries', name), texts[index] ?? '')
  })
}

void test('AC-14: two builds with entries files made in another order write byte-identical entries.json', async () => {
  const copy = copyOf('entries-shop')
  try {
    await buildProject(copy.root)
    const first = entriesIn(copy.root)
    recreate(copy.root, ['schedules.ts', 'agents.ts'])
    await buildProject(copy.root)
    assert.equal(entriesIn(copy.root), first)
    const parsed: unknown = JSON.parse(first)
    assert.ok(checkEntries(parsed).ok)
    assert.doesNotMatch(first, new RegExp(copy.root.replace(/[/\\]/g, '.')))
  } finally {
    copy.drop()
  }
})

void test('AC-14: routes sort by kind, address and agent, with the prefix in the address', async () => {
  const project = await loadProject(rootOf('entries-shop'))
  const routes = await readEntries(project)
  const forward = compileEntries(project, routes)
  assert.equal(entriesText(compileEntries(project, [...routes].reverse())), entriesText(forward))
  assert.deepEqual(
    forward.routes.map(({ kind, address, agent }) => `${kind} ${address} ${agent}`),
    ['http /shop/alpha alpha', 'mcp /mcp alpha', 'schedule daily at 06:00 Europe/Amsterdam beta'],
  )
  assert.deepEqual(forward.routes[0], {
    kind: 'http',
    address: '/shop/alpha',
    agent: 'alpha',
    file: 'entries/agents.ts',
    group: 'shop',
    auth: { kind: 'api-key' },
    public: false,
    rateLimit: { count: 60, per: 'min' },
  })
  assert.deepEqual(forward.routes[2]?.schedule, {
    cadence: 'daily',
    hour: 6,
    minute: 0,
    zone: 'Europe/Amsterdam',
  })
})

void test('AC-14: a hand-broken entries document fails the check with invalid-entries', () => {
  assert.throws(
    () => checkedEntries({ entries: 1, routes: [{ kind: 'webhook' }] }),
    (error: unknown) => error instanceof BuildError && error.code === 'invalid-entries',
  )
})
