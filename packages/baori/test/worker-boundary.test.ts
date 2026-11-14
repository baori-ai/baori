import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { createServer, type Server } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { after, before, test } from 'node:test'

import type { RunningWorker } from '../src/worker/index.js'
import { context, post, shopRoot, startShop, stated } from './worker-support.js'

const envFile = join(shopRoot, '.env')
const outside = realpathSync(mkdtempSync(join(tmpdir(), 'baori-outside-')))
const secret = join(outside, 'secret.txt')
let worker: RunningWorker
let canary: Server
let port = 0
let connections = 0

before(async () => {
  writeFileSync(envFile, 'API_KEY=fake-key\n')
  writeFileSync(secret, 'kept')
  process.env.BAORI_FAKE_KEY = 'fake-key'
  process.env.NODE_OPTIONS = '--no-warnings'
  canary = createServer((socket) => {
    connections += 1
    socket.destroy()
  })
  await new Promise<void>((resolve) => canary.listen(0, '127.0.0.1', resolve))
  const address = canary.address()
  port = typeof address === 'object' && address !== null ? address.port : 0
  worker = await startShop()
})

after(async () => {
  await worker.stop()
  canary.close()
  rmSync(envFile, { force: true })
  rmSync(outside, { recursive: true, force: true })
  Reflect.deleteProperty(process.env, 'BAORI_FAKE_KEY')
  Reflect.deleteProperty(process.env, 'NODE_OPTIONS')
})

const tries = (what: string, target?: string) =>
  post(worker, '/execute', { path: 'triesIt', input: { what, target, port }, context })

const reports = async (): Promise<Record<string, unknown>> => {
  const raw = await post(worker, '/execute', { path: 'reports', input: {}, context })
  return raw.json.output as Record<string, unknown>
}

const denied = [
  'connect',
  'fetch',
  'dgram',
  'lookup',
  'resolve',
  'listen',
  'spawn',
  'thread',
  'readEnv',
]

for (const what of denied) {
  void test(`a tool trying ${what} is denied and the failure names the denial`, async () => {
    const failure = stated(await tries(what))
    assert.equal(failure.retryable, false)
    assert.match(failure.message, /TriesIt was denied \(ERR_ACCESS_DENIED\)/)
  })
}

void test('AC-10: nothing a denied tool tried reached the canary', () => {
  assert.equal(connections, 0)
})

void test('a write outside scratch is denied and leaves nothing', async () => {
  const target = join(outside, 'written.txt')
  assert.match(stated(await tries('writeOutside', target)).message, /ERR_ACCESS_DENIED/)
  assert.equal(existsSync(target), false)
})

void test('AC-10: a tool cannot make a link in scratch that points outside, to read through it', async () => {
  assert.match(stated(await tries('linkAndRead', secret)).message, /ERR_ACCESS_DENIED/)
})

void test('AC-10: a tool cannot make a link in scratch that points outside, to write through it', async () => {
  assert.match(stated(await tries('linkAndWrite', secret)).message, /ERR_ACCESS_DENIED/)
  assert.equal(readFileSync(secret, 'utf8'), 'kept')
})

void test('a tool cannot make a hard link to a file outside', async () => {
  assert.match(stated(await tries('hardLink', secret)).message, /ERR_ACCESS_DENIED/)
})

void test('AC-10: a write and a read in scratch work and survive between calls, on its real path', async () => {
  const write = await post(worker, '/execute', {
    path: 'inScratch',
    input: { text: 'hello' },
    context,
  })
  assert.equal((write.json.output as { text: string }).text, 'hello')
  const read = await post(worker, '/execute', { path: 'inScratch', input: {}, context })
  assert.equal((read.json.output as { text: string }).text, 'hello')
  const { tmpdir: scratch } = await reports()
  assert.equal(realpathSync(String(scratch)), scratch)
})

void test('the environment holds only TMPDIR, whatever the parent holds', async () => {
  const { env, tmpdir: scratch } = await reports()
  assert.deepEqual(env, { TMPDIR: scratch })
})

void test('the flags grant no network, child process, worker thread or addons', async () => {
  const { execArgv } = await reports()
  const flags = (execArgv as string[]).join(' ')
  for (const flag of ['--allow-net', '--allow-child-process', '--allow-worker', '--allow-addons']) {
    assert.ok(!flags.includes(flag), flag)
  }
  assert.ok(flags.includes('--permission'))
  assert.equal((execArgv as string[]).filter((one) => one.startsWith('--allow-fs-write')).length, 1)
})

void test("the working directory is the worker's snapshot of the project root", async () => {
  const { cwd, tmpdir: scratch } = await reports()
  assert.equal(cwd, join(dirname(String(scratch)), 'project'))
  assert.notEqual(cwd, realpathSync(shopRoot))
  assert.ok(existsSync(join(cwd, 'app/agents/shop/Shop.ts')))
})

void test('AC-11: a tool finds no process.send, no channel, no disconnect and no message listener', async () => {
  const report = await reports()
  const { send, channel, hidden, oldChannel, messageListeners } = report
  const { disconnect, hiddenDisconnect } = report
  assert.deepEqual(
    { send, channel, hidden, oldChannel, messageListeners, disconnect, hiddenDisconnect },
    {
      send: 'undefined',
      channel: 'undefined',
      hidden: 'undefined',
      oldChannel: 'undefined',
      messageListeners: 0,
      disconnect: 'undefined',
      hiddenDisconnect: 'undefined',
    },
  )
})
