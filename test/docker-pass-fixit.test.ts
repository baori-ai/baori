import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs'
import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

// Docker pass fixes of the MCP fix-it loop, over the real MCP binary on stdio against a loopback server: it fails
// closed when the try count cannot be read (A-17), it stops and asks the person when a fix waits on one (A-18), and the
// session receipt is made from facts the AI gives, not by a hook (P2-10).

const repo = join(import.meta.dirname, '..')
const bin = fileURLToPath(new URL('../packages/mcp/bin/baori-mcp.js', import.meta.url))

/** What the loopback server answers on the fix-it route next. */
let reply: { status: number; body: unknown } = { status: 200, body: {} }
let server: Server
let origin = ''
const made: string[] = []

before(async () => {
  server = createServer((_request, response) => {
    response.writeHead(reply.status, { 'content-type': 'application/json' })
    response.end(JSON.stringify(reply.body))
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  origin = `http://127.0.0.1:${String((server.address() as AddressInfo).port)}`
})
after(() => {
  server.close()
  for (const root of made) rmSync(root, { recursive: true, force: true })
})

/** A project folder, connected to a server at the origin unless none is given. */
function project(at?: string): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-fixit-'))
  made.push(root)
  writeFileSync(join(root, 'baori.config.ts'), 'export default {}\n')
  if (at !== undefined) {
    mkdirSync(join(root, '.baori/local'), { recursive: true })
    writeFileSync(
      join(root, '.baori/local/connected-server.json'),
      JSON.stringify({
        origin: at,
        policyDigest: `sha256:${'a1'.repeat(32)}`,
        recordedAt: '2026-12-04T09:00:00.000Z',
      }),
    )
  }
  return root
}

const request = (id: number, name: string): string =>
  `${JSON.stringify({ jsonrpc: '2.0', id, method: 'tools/call', params: { name, arguments: {} } })}\n`

type Answers = Record<'fix' | 'tries' | 'status', Record<string, unknown>>

/** fix_propose, fix_try_list and project_status, called through the MCP binary in the project. */
async function ask(root: string): Promise<Answers> {
  const child = spawn(process.execPath, [bin], { cwd: root, stdio: ['pipe', 'pipe', 'pipe'] })
  let out = ''
  child.stdout.setEncoding('utf8').on('data', (chunk: string) => (out += chunk))
  const init = { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: {} }
  child.stdin.end(
    `${JSON.stringify({ jsonrpc: '2.0', id: 0, method: 'initialize', params: init })}\n` +
      request(1, 'fix_propose') +
      request(2, 'fix_try_list') +
      request(3, 'project_status'),
  )
  await new Promise((resolve) => child.once('close', resolve))
  const frames = out
    .split('\n')
    .filter((line) => line !== '')
    .map((line) => JSON.parse(line) as { id: number; result?: { structuredContent?: unknown } })
  const of = (id: number): Record<string, unknown> =>
    (frames.find((frame) => frame.id === id)?.result?.structuredContent ?? {}) as Record<
      string,
      unknown
    >
  return { fix: of(1), tries: of(2), status: of(3) }
}

const firstRow = (tries: Record<string, unknown>): Record<string, unknown> =>
  (tries.tries as Record<string, unknown>[] | undefined)?.[0] ?? {}

// @obligation AC-601
void test('AC-601: with no laptop record, a 429, a 500, a 404 or no answer, fix_propose proposes nothing and asks the person', async () => {
  const closed = 'http://127.0.0.1:9'
  const cases: [string, string | undefined, number, unknown][] = [
    ['no record', undefined, 200, {}],
    ['429', origin, 429, { code: 'rate-limited', sentence: 'Slow down.' }],
    ['500', origin, 500, {}],
    ['404', origin, 404, {}],
    ['no answer', closed, 200, {}],
    ['a 200 without the wait', origin, 200, { failed_tries: 0 }],
  ]
  for (const [what, at, status, body] of cases) {
    reply = { status, body }
    const { fix, tries } = await ask(project(at))
    assert.equal(fix.stopped, true, what)
    assert.equal(fix.needs_person, true, what)
    assert.equal(fix.command, undefined, what)
    assert.equal(fix.failed_tries, undefined, what)
    assert.equal(fix.sentence, 'Baori cannot read the try count; ask the person.', what)
    assert.equal(firstRow(tries).try_count_known, false, what)
    assert.equal(firstRow(tries).stopped, true, what)
  }
})

// @obligation AC-601
void test('AC-601: project_status shows the try count as unknown, and a 200 with a count still proposes', async () => {
  reply = { status: 500, body: {} }
  const unread = (await ask(project(origin))).status
  assert.equal(unread.connected, true)
  assert.equal(unread.try_count_known, false)
  assert.equal(unread.failed_tries, undefined)
  assert.match(String(unread.sentence), /cannot read the try count/u)
  reply = { status: 200, body: { failed_tries: 1, waiting_on_person: false } }
  const { fix, status } = await ask(project(origin))
  assert.equal(status.try_count_known, true)
  assert.equal(status.failed_tries, 1)
  assert.equal(fix.stopped, false)
  assert.equal(fix.needs_person, false)
  assert.equal(fix.failed_tries, 1)
  assert.equal(fix.command, 'baori release --env staging')
})

// @obligation AC-604
void test('AC-604: when a fix waits on a person, fix_propose answers waiting and needs_person and proposes no try', async () => {
  reply = { status: 200, body: { failed_tries: 0, waiting_on_person: true } }
  const { fix, tries, status } = await ask(project(origin))
  assert.equal(fix.waiting, true)
  assert.equal(fix.needs_person, true)
  assert.equal(fix.stopped, true)
  assert.equal(fix.command, undefined)
  assert.equal(fix.failed_tries, 0)
  assert.match(String(fix.sentence), /^Waiting on you: the trust policy refused the last try/u)
  assert.deepEqual(firstRow(tries), {
    environment: 'staging',
    try_count_known: true,
    failed_tries: 0,
    waiting_on_person: true,
    limit: 3,
    stopped: true,
  })
  assert.equal(status.waiting_on_person, true)
})

/** Every file under a folder, as paths relative to the repo. */
function filesUnder(folder: string): string[] {
  return readdirSync(join(repo, folder), { recursive: true, encoding: 'utf8' })
    .map((file) => join(folder, file))
    .filter((file) => statSync(join(repo, file)).isFile())
}

// @obligation AC-605
void test('AC-605: no plugin hook claims to write the session facts, and receipt-seams says the AI gives them', () => {
  const plugin = JSON.parse(readFileSync(join(repo, 'plugins/baori/plugin.json'), 'utf8')) as {
    hooks?: Record<string, unknown>
  }
  assert.equal(Object.keys(plugin.hooks ?? {}).includes('Stop'), false)
  for (const file of filesUnder('plugins/baori'))
    assert.doesNotMatch(readFileSync(join(repo, file), 'utf8'), /session\/facts\.json/u, file)
  const seams = readFileSync(join(repo, 'packages/baori/src/cli/receipt/receipt-seams.ts'), 'utf8')
  assert.doesNotMatch(seams, /Stop hook/u)
  assert.match(seams, /No hook writes the session facts/u)
  assert.match(seams, /The AI supplies\s+\*?\s*them through the MCP tool session_receipt_save/u)
})
