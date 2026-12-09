// @obligation AC-5
// @obligation AC-6
import assert from 'node:assert/strict'
import { type ChildProcess, spawn } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

const worker = join(import.meta.dirname, '../docker/runtime/worker.mjs')

const launch = (env: Record<string, string>): ChildProcess =>
  spawn(globalThis.process.execPath, [worker], {
    env: { PATH: globalThis.process.env.PATH ?? '', ...env },
    stdio: ['ignore', 'ignore', 'pipe'],
  })

/** Resolves with the worker's stderr once it says it is listening, which it says after the port file is in place. */
const listening = (child: ChildProcess): Promise<string> =>
  new Promise((resolve, reject) => {
    let said = ''
    child.stderr?.on('data', (chunk: Buffer) => {
      said += String(chunk)
      if (said.includes('listening')) resolve(said)
    })
    child.once('exit', (code) => {
      reject(new Error(`the worker stopped with ${String(code)} before listening: ${said}`))
    })
  })

const bounded = { timeout: 10_000 }

const stopped = (child: ChildProcess): Promise<number | null> =>
  new Promise((resolve) => child.once('exit', resolve))

void test(
  'AC-6: with port 0 the worker binds a free loopback port and writes it to the port file',
  bounded,
  async () => {
    const dir = mkdtempSync(join(tmpdir(), 'worker-port-'))
    const file = join(dir, 'worker.port')
    const child = launch({ BAORI_WORKER_PORT: '0', BAORI_WORKER_PORT_FILE: file })
    try {
      await listening(child)
      assert.ok(existsSync(file), 'the worker said it listens before writing the port file')
      const port = Number(readFileSync(file, 'utf8'))
      assert.ok(Number.isInteger(port) && port >= 1 && port <= 65535, 'the file holds a port')
      const answer = await fetch(`http://127.0.0.1:${String(port)}/version`)
      assert.match(await answer.text(), /^v\d+/)
    } finally {
      child.kill()
      await stopped(child)
      rmSync(dir, { recursive: true, force: true })
    }
  },
)

void test(
  'AC-5: the worker listens on the port BAORI_WORKER_PORT names, on loopback only',
  bounded,
  async () => {
    const dir = mkdtempSync(join(tmpdir(), 'worker-port-'))
    const file = join(dir, 'worker.port')
    const probe = launch({ BAORI_WORKER_PORT: '0', BAORI_WORKER_PORT_FILE: file })
    await listening(probe)
    const free = Number(readFileSync(file, 'utf8'))
    probe.kill()
    await stopped(probe)
    const child = launch({ BAORI_WORKER_PORT: String(free), BAORI_WORKER_PORT_FILE: file })
    try {
      assert.match(await listening(child), new RegExp(`127\\.0\\.0\\.1:${String(free)} `))
      assert.equal((await fetch(`http://127.0.0.1:${String(free)}/health`)).status, 200)
    } finally {
      child.kill()
      await stopped(child)
      rmSync(dir, { recursive: true, force: true })
    }
  },
)

void test(
  'AC-5: a port outside 0 to 65535 stops the worker naming the setting',
  bounded,
  async () => {
    for (const bad of ['65536', '-1', 'abc', '43.5', ' 4318']) {
      const child = launch({ BAORI_WORKER_PORT: bad })
      let said = ''
      child.stderr?.on('data', (chunk: Buffer) => (said += String(chunk)))
      const code = await stopped(child)
      assert.notEqual(code, 0, `${bad} was accepted`)
      assert.match(said, /BAORI_WORKER_PORT/)
    }
  },
)
