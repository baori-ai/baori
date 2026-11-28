import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, test } from 'node:test'

import type { BaoriState } from '../src/seams/ai-first.js'
import { createStateWriter, HEARTBEAT_EXPIRY_MS, startHeartbeat } from '../src/state/state-file.js'
import {
  createStateReader,
  heartbeatStatus,
  type StateReaderParts,
} from '../src/state/state-read.js'

const T0 = new Date('2026-11-27T10:00:00.000Z')
const BOOT = 'boot-a'
const base: BaoriState = {
  schema_version: '1.0.0',
  doc_type: 'baori.state',
  source: 'baori',
  as_of: '2026-11-27T09:59:00Z',
  project: { name: 'refund-helper' },
  alive: [],
  chapter: 'see',
  waiting: [],
}
const at = (ms: number): Date => new Date(T0.getTime() + ms)
const live: StateReaderParts = { pidAlive: () => true, isTracked: () => Promise.resolve(false) }

let root = ''
beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), 'baori-state-'))
})
afterEach(() => {
  rmSync(root, { recursive: true, force: true })
})
const writer = (pid = 4242) => createStateWriter({ pid, bootId: BOOT, clock: () => T0 })

// @obligation AC-40 AC-41 AC-42
void describe('state file', () => {
  void test('writes atomically, validated, and leaves no temp file', async () => {
    await writer().write(root, base)
    assert.deepEqual(readdirSync(join(root, '.baori')), ['state.json'])
    const state = JSON.parse(readFileSync(join(root, '.baori', 'state.json'), 'utf8')) as BaoriState
    assert.equal(state.alive[0]?.pid, 4242)
    assert.equal(state.alive[0].expires_at, at(HEARTBEAT_EXPIRY_MS).toISOString())
  })

  void test('refuses an invalid state and says the next step', async () => {
    const bad = { ...base, chapter: 7 } as unknown as BaoriState
    await assert.rejects(writer().write(root, bad), /Fix that field/u)
    assert.deepEqual(readdirSync(root), [])
  })

  void test('a heartbeat before any state is refused with the next step', async () => {
    await assert.rejects(writer().heartbeat(root, T0), /Write the state first/u)
  })

  void test('AC-40 a pid from another boot or past expiry does not count', async () => {
    await writer().write(root, base)
    const reader = createStateReader(live)
    assert.equal((await reader.read(root, at(1000), BOOT))?.alive.length, 1)
    assert.equal((await reader.read(root, at(1000), 'boot-b'))?.alive.length, 0)
    assert.equal((await reader.read(root, at(HEARTBEAT_EXPIRY_MS + 1), BOOT))?.alive.length, 0)
    const dead = createStateReader({ ...live, pidAlive: () => false })
    assert.equal((await dead.read(root, at(1000), BOOT))?.alive.length, 0)
  })

  void test('AC-41 a git-tracked copy is ignored by the reader', async () => {
    await writer().write(root, base)
    assert.notEqual(await createStateReader(live).read(root, at(1), BOOT), null)
    const tracked = createStateReader({ ...live, isTracked: () => Promise.resolve(true) })
    assert.equal(await tracked.read(root, at(1), BOOT), null)
  })

  void test('AC-41 the real git check sees a tracked file', async () => {
    await writer().write(root, base)
    const git = (...args: string[]): void => {
      execFileSync('git', args, { cwd: root, stdio: 'ignore' })
    }
    git('init', '-q')
    git('add', '-f', '.baori/state.json')
    const reader = createStateReader({ pidAlive: () => true })
    assert.equal(await reader.read(root, at(1), BOOT), null)
  })

  void test('AC-40 AC-41 outside git and with the real pid check, this process reads as live', async () => {
    await writer(process.pid).write(root, base)
    const reader = createStateReader()
    assert.equal((await reader.read(root, at(1000), BOOT))?.alive.length, 1)
  })

  void test('a file of the wrong shape reads as nothing', async () => {
    await writer().write(root, base)
    writeFileSync(join(root, '.baori', 'state.json'), JSON.stringify({ chapter: 7 }))
    assert.equal(await createStateReader(live).read(root, T0, BOOT), null)
  })

  void test('a missing or broken file reads as nothing', async () => {
    const reader = createStateReader(live)
    assert.equal(await reader.read(root, T0, BOOT), null)
    await writer().write(root, base)
    writeFileSync(join(root, '.baori', 'state.json'), '{nope')
    assert.equal(await reader.read(root, T0, BOOT), null)
  })

  void test('AC-42 a heartbeat past the stale threshold reads stale, and no network is used', async () => {
    const real = globalThis.fetch
    let calls = 0
    globalThis.fetch = () => {
      calls += 1
      return Promise.reject(new Error('no network'))
    }
    try {
      await writer().write(root, base)
      const reader = createStateReader(live)
      assert.equal(await heartbeatStatus(reader, { root, now: at(1000), bootId: BOOT }), 'fresh')
      await writer().heartbeat(root, at(60_000))
      assert.equal(await heartbeatStatus(reader, { root, now: at(100_000), bootId: BOOT }), 'fresh')
      assert.equal(
        await heartbeatStatus(reader, {
          root,
          now: at(60_000 + HEARTBEAT_EXPIRY_MS),
          bootId: BOOT,
        }),
        'stale',
      )
      assert.equal(
        await heartbeatStatus(reader, { root: join(root, 'none'), now: T0, bootId: BOOT }),
        'absent',
      )
    } finally {
      globalThis.fetch = real
    }
    assert.equal(calls, 0)
  })

  void test('the heartbeat loop refreshes on its interval and stops', async () => {
    await writer().write(root, base)
    let tick: () => void = () => undefined
    let stopped = false
    const errors: unknown[] = []
    const beats: Promise<void>[] = []
    const inner = writer()
    const counted: typeof inner = {
      ...inner,
      heartbeat: (folder, when) => {
        const beat = inner.heartbeat(folder, when)
        beats.push(beat)
        return beat
      },
    }
    const stop = startHeartbeat(
      counted,
      { root, clock: () => at(30_000), onError: (e) => errors.push(e) },
      {
        every: (run) => {
          tick = run
          return 1
        },
        stop: () => {
          stopped = true
        },
      },
    )
    tick()
    await Promise.all(beats)
    const state = JSON.parse(readFileSync(join(root, '.baori', 'state.json'), 'utf8')) as BaoriState
    assert.equal(state.alive[0]?.written_at, at(30_000).toISOString())
    stop()
    assert.ok(stopped)
    assert.deepEqual(errors, [])
  })
})
