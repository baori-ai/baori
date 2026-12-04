// @obligation AC-902
import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkEntries } from '@baori/contract'

import { waysTable } from '../src/cli/entries/table.js'
import { main } from '../src/cli/main.js'
import { rootOf } from './__fixtures__/compile.js'
import { keep } from './cli-support.js'

void test('AC-37: entries:list prints kind, address, agent, module, auth and rate limit, compiled fresh', async () => {
  const io = keep(rootOf('entries-shop'))
  assert.equal(await main(['entries:list'], io), 0, io.errors.join('\n'))
  assert.deepEqual(io.lines, [
    'kind      address                          agent  module  auth     rate limit',
    'http      /shop/alpha                      alpha  -       api-key  60/min',
    'mcp       /mcp                             alpha  -       api-key  60/min',
    'schedule  daily at 06:00 Europe/Amsterdam  beta   -       api-key  -',
  ])
})

void test('FR-74: --json prints the entries document', async () => {
  const io = keep(rootOf('entries-shop'))
  assert.equal(await main(['entries:list', '--json'], io), 0)
  assert.ok(checkEntries(JSON.parse(io.lines.join(''))).ok)
})

void test('FR-77: with no route it says nothing is reachable and points at entries/', async () => {
  const io = keep(rootOf('cli-shop'))
  assert.equal(await main(['entries:list'], io), 0)
  assert.deepEqual(io.lines, ['Nothing is reachable from outside: entries/ routes no agent.'])
  const empty = keep(mkdtempSync(join(tmpdir(), 'baori-none-')))
  assert.equal(await main(['entries:list'], empty), 1)
})

void test('the table words a public route and a group scope', () => {
  const lines = waysTable({
    entries: 1,
    routes: [
      {
        kind: 'http',
        address: '/o',
        agent: 'o',
        file: 'entries/a.ts',
        auth: { kind: 'none' },
        public: true,
      },
      {
        kind: 'mcp',
        address: '/mcp',
        agent: 'r',
        module: 'support',
        file: 'entries/a.ts',
        auth: { kind: 'api-key', scope: 'support' },
        public: false,
      },
    ],
  })
  assert.match(lines[1] ?? '', /none, this machine only/)
  assert.match(lines[2] ?? '', /support +api-key support:\*/)
})

void test('AC-902: a config that cannot load stops entries:list with exit 1 and a sentence', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-badconfig-'))
  mkdirSync(join(root, 'app', 'agents'), { recursive: true })
  writeFileSync(join(root, 'baori.config.ts'), "throw new Error('this config will not load')\n")
  const io = keep(root)
  assert.equal(await main(['entries:list'], io), 1)
  assert.ok(io.errors.length > 0 && io.errors.join('').trim() !== '')
})
