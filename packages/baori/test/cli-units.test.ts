import assert from 'node:assert/strict'
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { bannerOf } from '../src/cli/dev/banner.js'

const noRoutes = { entries: 1 as const, routes: [] }
import { floorRefusal } from '../src/cli/floor.js'
import { main } from '../src/cli/main.js'
import { devPortOf } from '../src/cli/parse-flags.js'
import { shellQuote } from '../src/cli/dev/shell-quote.js'
import { splitLines } from '../src/worker/line-splitter.js'
import { keep } from './cli-support.js'

const guardUrl = 'http://127.0.0.1:4317'
const agents = [{ name: 'refund', module: 'support' }]

void test('AC-25: the floor refuses 24.99.0 with its sentence and passes 25.0.0 and 26.0.0', () => {
  assert.equal(floorRefusal('24.99.0'), 'Baori needs Node 25 or newer. This is Node 24.99.0.')
  assert.equal(floorRefusal('25.0.0'), undefined)
  assert.equal(floorRefusal('26.0.0'), undefined)
})

void test('AC-27: a line split across two chunks and a last line with no newline each come out once', () => {
  const seen: string[] = []
  const lines = splitLines((line) => seen.push(line))
  lines.push('one ')
  lines.push('line\ntwo\r\nlast')
  assert.deepEqual(seen, ['one line', 'two'])
  lines.end()
  lines.end()
  assert.deepEqual(seen, ['one line', 'two', 'last'])
})

void test('AC-17: the view link heads the block after a blank line, and the old closing line is gone', () => {
  const block = bannerOf({
    agents,
    guardUrl,
    start: { agent: 'refund', sample: { a: 1 } },
    entries: noRoutes,
  })
  const lines = block.split('\n')
  assert.equal(lines[0], '')
  assert.equal(lines[1], `View: ${guardUrl}/`)
  assert.equal(
    lines[2],
    'Nothing is reachable from outside: no agent has a route. Add one in entries/, such as entries/agents.ts.',
  )
  assert.equal(lines[3], 'Agents:')
  assert.ok(!block.includes('arrives in the next step'))
})

void test('AC-37: the View line, then the ways-in table, then the dev key with a start command that carries it', () => {
  const route = {
    kind: 'http' as const,
    address: '/support/refunds',
    agent: 'refund',
    module: 'support',
    file: 'entries/agents.ts',
    auth: { kind: 'api-key' as const },
    public: false,
  }
  const lines = bannerOf({
    agents,
    guardUrl,
    start: { agent: 'refund' },
    entries: { entries: 1, routes: [route] },
  }).split('\n')
  assert.equal(lines[1], `View: ${guardUrl}/`)
  assert.equal(lines[2], 'Ways in:')
  assert.match(lines[3] ?? '', /^ {2}kind +address +agent +module +auth +rate limit$/)
  assert.match(lines[4] ?? '', /^ {2}http +\/support\/refunds +refund +support +api-key +-$/)
  const dev = lines.findIndex((line) => line.startsWith('Dev key: DEV_KEY is in use'))
  const start = lines.findIndex((line) => line.includes('authorization: Bearer DEV_KEY'))
  assert.ok(dev > 4 && start > dev)
})

void test('the block prints in the order of FR-26, whole', () => {
  const block = bannerOf({
    agents,
    guardUrl,
    start: { agent: 'refund', sample: { a: 1 } },
    entries: noRoutes,
  })
  const order = [
    'refund (support)',
    `Run API: ${guardUrl}/api/runs`,
    `curl -sS -X POST '${guardUrl}/api/runs'`,
    `Watch its events: ${guardUrl}/api/runs/<runId>/events`,
    'The <runId> comes from the answer',
    `Approvals: ${guardUrl}/api/approvals`,
    '-d \'{"decision":"approved","by":"<an approver named in config/approvers.ts>","revision":<revision>}\'',
  ]
  const at = order.map((part) => block.indexOf(part))
  assert.ok(!at.includes(-1), block)
  assert.deepEqual(
    at,
    [...at].sort((a, b) => a - b),
  )
  assert.ok(!block.includes('<input>'))
})

void test('an agent with no sample gets a marked spot, and one with no module says so', () => {
  const block = bannerOf({
    agents: [{ name: 'solo', module: null }],
    guardUrl,
    start: { agent: 'solo' },
    entries: noRoutes,
  })
  assert.ok(block.includes('solo (no module)'))
  assert.ok(block.includes('"input":<input>'))
  assert.ok(block.includes('Put the input in place of <input>.'))
})

void test('AC-26: a hostile name and sample run through sh arrive as data and nothing runs', () => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-quote-'))
  const curl = join(folder, 'curl')
  const seen = join(folder, 'seen')
  const canary = join(folder, 'canary')
  writeFileSync(curl, `#!/bin/sh\nfor a in "$@"; do printf '%s\\n' "$a"; done > "${seen}"\n`)
  chmodSync(curl, 0o755)
  const agent = `it's$(touch ${canary})`
  const sample = { note: `'; touch ${canary}; '$(touch ${canary})` }
  const block = bannerOf({ agents, guardUrl, start: { agent, sample }, entries: noRoutes })
  const command = block
    .split('\n')
    .find((line) => line.includes('/api/runs') && line.includes('curl'))
  const run = spawnSync('sh', ['-c', String(command)], {
    env: { PATH: `${folder}:/bin:/usr/bin` },
  })
  assert.equal(run.status, 0, String(run.stderr))
  const body = readFileSync(seen, 'utf8').trim().split('\n').at(-1)
  assert.deepEqual(JSON.parse(String(body)), { agent, input: sample })
  assert.equal(spawnSync('test', ['-e', canary]).status, 1)
  rmSync(folder, { recursive: true, force: true })
})

void test('shell quoting holds a lone quote', () => {
  assert.equal(shellQuote("a'b"), `'a'\\''b'`)
})

const badLines: readonly [string, readonly string[], RegExp][] = [
  [
    'no command',
    [],
    /^baori needs a command\. Run baori create, baori build, baori dev, baori doctor, baori explain, baori story, baori entries:list, baori connections:accept, baori connections:record, baori make:agent, baori make:step, baori make:tool, baori make:approval, baori make:notification, baori make:event, baori make:connector, baori make:memory, baori make:knowledge, baori make:channel, baori make:skill, baori make:eval, baori make:package, baori stub:publish, baori eval:capture, baori knowledge:sync, baori key:create, baori key:list, baori key:revoke, baori key:presence, baori subject:show, baori subject:erase, baori subject:correct, baori erase, baori release, baori rollback, baori deploy, baori band, baori preview, baori receipt, baori risk, baori trust-card, baori leave or baori test --scale\.$/,
  ],
  ['an unknown command', ['launch'], /^launch is not a baori command\./],
  ['an unknown flag on build', ['build', '--nope'], /^baori build has no flag --nope\./],
  ['an unknown flag on dev', ['dev', '--json'], /^baori dev has no flag --json\./],
  ['a word after the command', ['build', 'extra'], /^baori build takes no extra\./],
  ['--agent with no value', ['build', '--agent'], /^--agent needs a value\./],
  ['--json with a value', ['build', '--json=yes'], /^--json takes no value\./],
  ['--port abc', ['dev', '--port', 'abc'], /^--port takes a port number from 0 to 65535, and abc/],
  ['--port -1', ['dev', '--port=-1'], /and -1 is not one/],
  ['--port 70000', ['dev', '--port', '70000'], /and 70000 is not one/],
]

void test('AC-24: --port 0 is taken as 0, which picks a free port', () => {
  assert.equal(devPortOf(['--port', '0']), 0)
})

for (const [name, args, sentence] of badLines) {
  void test(`AC-24: ${name} exits 1 with a plain sentence and no stack trace`, async () => {
    const io = keep(tmpdir())
    assert.equal(await main(args, io), 1)
    assert.equal(io.errors.length, 1)
    assert.match(String(io.errors[0]), sentence)
    assert.ok(!String(io.errors[0]).includes('    at '))
    assert.deepEqual(io.lines, [])
  })
}
