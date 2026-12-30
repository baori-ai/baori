import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { guardSlotOf } from '../src/cli/dev/rebuild/guard-slot.js'
import { nextWorker } from '../src/cli/dev/next-worker.js'
import { plansNow, watchRebuilds } from '../src/cli/dev/rebuild/rebuild-watch.js'
import {
  guardFilesDigest,
  sourceBuilds,
  sourcesFingerprint,
} from '../src/cli/dev/rebuild/sources.js'
import { workerSetOf } from '../src/cli/dev/worker-set.js'
import type { GuardProcess } from '../src/cli/guard-process.js'
import { buildProject } from '../src/cli/build/build-project.js'
import { guardStopped } from '../src/errors/cli.js'
import type { ChildExit, RunningWorker } from '../src/worker/index.js'
import { copyOf, keep, until } from './cli-support.js'

const folders: string[] = []
after(() => {
  for (const folder of folders) rmSync(folder, { recursive: true, force: true })
})

const emptyProject = (): string => {
  const root = mkdtempSync(join(tmpdir(), 'baori-sources-'))
  folders.push(root)
  mkdirSync(join(root, 'config'))
  mkdirSync(join(root, 'entries/web'), { recursive: true })
  mkdirSync(join(root, '.baori'))
  return root
}

interface FakeGuard extends GuardProcess {
  readonly end: (exit: ChildExit) => void
  readonly asked: { readonly worker: string; readonly port: number }
}

function fakeGuard(worker: string, port: number): FakeGuard {
  let end: (exit: ChildExit) => void = () => undefined
  const exited = new Promise<ChildExit>((resolve) => {
    end = resolve
  })
  const stop = async (): Promise<void> => {
    end({ code: 0, signal: null })
    await exited
  }
  return { url: 'http://127.0.0.1:4321', exited, stop, end, asked: { worker, port } }
}

const fakeWorker = (url: string): RunningWorker & { stops: () => number } => {
  let stops = 0
  return {
    url,
    exited: new Promise(() => undefined),
    stops: () => stops,
    stop: () => {
      stops += 1
      return Promise.resolve()
    },
  }
}

void test('AC-17: baori.config.ts and each file of config/ and entries/ counts as a source, and nothing else does', () => {
  const root = emptyProject()
  let before = sourcesFingerprint(root)
  for (const file of ['baori.config.ts', 'config/approvers.ts', 'entries/web/shop.ts']) {
    writeFileSync(join(root, file), 'export {}\n')
    const now = sourcesFingerprint(root)
    assert.notEqual(now, before, file)
    before = now
  }
  writeFileSync(join(root, 'config/.approvers.ts.swp'), 'x')
  writeFileSync(join(root, 'notes.md'), 'x')
  assert.equal(sourcesFingerprint(root), before)
})

void test('AC-17: a build that changes a file the guard read at its start is told apart; the ways in are not such a file', () => {
  const root = emptyProject()
  const before = guardFilesDigest(root, false)
  writeFileSync(join(root, '.baori/entries.json'), '{}')
  writeFileSync(join(root, 'baori.config.ts'), 'export {}\n')
  assert.equal(guardFilesDigest(root, false), before)
  assert.notEqual(guardFilesDigest(root, true), before)
  writeFileSync(join(root, '.baori/approvers.json'), '{}')
  assert.notEqual(guardFilesDigest(root, false), before)
})

void test('AC-17: a config that does not build says why, keeps what runs and is not built again until it changes', async () => {
  const copy = copyOf('cli-shop')
  folders.push(copy.root)
  const tick = sourceBuilds(copy.root, sourcesFingerprint(copy.root))
  mkdirSync(join(copy.root, 'config'))
  writeFileSync(join(copy.root, 'config/connections.ts'), "throw new Error('half saved')\n")
  await tick()
  await assert.rejects(tick(), /The rebuild did not land, so the old plans and worker stay/u)
  await tick()
})

void test('AC-17: a restart keeps the address, ends no dev, and a later crash of the new guard does', async () => {
  const started: FakeGuard[] = []
  let read = 'a'
  const slot = await guardSlotOf(
    (worker, port) => {
      const guard = fakeGuard(worker, port)
      started.push(guard)
      return Promise.resolve(guard)
    },
    { worker: 'http://w1', port: 0, digest: () => read },
  )
  assert.equal(slot.stale(), false)
  read = 'b'
  assert.equal(slot.stale(), true)
  let ended: ChildExit | undefined
  void slot.part.exited.then((exit) => {
    ended = exit
  })
  await slot.restart('http://w2')
  assert.equal(slot.stale(), false)
  assert.deepEqual(started[1]?.asked, { worker: 'http://w2', port: 4321 })
  assert.equal(ended, undefined)
  started[1].end({ code: 7, signal: null })
  assert.deepEqual(await slot.part.exited, { code: 7, signal: null })
})

void test('AC-17: a guard that will not start again ends dev with its own sentence, and the new worker stops', async () => {
  const copy = copyOf('cli-shop')
  folders.push(copy.root)
  await buildProject(copy.root)
  let starts = 0
  const slot = await guardSlotOf(
    (worker, port) => {
      starts += 1
      return starts === 1
        ? Promise.resolve(fakeGuard(worker, port))
        : Promise.reject(guardStopped('the store cannot be opened'))
    },
    { worker: 'http://w1', port: 0, digest: () => '' },
  )
  const worker = fakeWorker('http://w2')
  const io = keep(copy.root)
  const stage = { root: copy.root, guardUrl: slot.url, samples: join(copy.root, 'samples'), io }
  await nextWorker({
    ...stage,
    start: () => Promise.resolve(worker),
    onSwapped: () => assert.fail('nothing was swapped'),
    restart: ({ url }) => slot.restart(url),
  })
  assert.match(io.errors.join('\n'), /^The guard stopped before it was serving: the store cannot/u)
  assert.equal(worker.stops(), 1)
  assert.deepEqual(await slot.part.exited, { code: 0, signal: null })
})

void test('AC-17: a guard started again counts its workers from the first, so every earlier one stops', async () => {
  const [first, second] = [fakeWorker('http://w1'), fakeWorker('http://w2')]
  const set = workerSetOf(first)
  await set.replace(second)
  assert.deepEqual([first.stops(), second.stops(), set.count()], [1, 0, 1])
  await set.retire([{ generation: 0, current: true, liveRuns: 0 }])
  assert.equal(second.stops(), 0)
})

void test('AC-17: a live run is not started again: dev says to start it again, so its keys are checked first', async () => {
  const copy = copyOf('cli-shop')
  folders.push(copy.root)
  await buildProject(copy.root)
  const io = keep(copy.root)
  const guard = await guardSlotOf((worker, port) => Promise.resolve(fakeGuard(worker, port)), {
    worker: 'http://w1',
    port: 0,
    digest: () => String(performance.now()),
  })
  const stop = watchRebuilds({
    root: copy.root,
    baseline: { plans: plansNow(copy.root), sources: 'an earlier config' },
    samples: join(copy.root, 'samples'),
    io,
    guard: { ...guard, restart: () => Promise.reject(new Error('a live run was restarted')) },
    set: workerSetOf(fakeWorker('http://w1')),
    live: true,
  })
  await until(
    () => io.errors.some((line) => line.includes('stop baori dev and start it again')),
    'the live sentence',
  )
  await stop()
  assert.ok(!io.errors.some((line) => line.includes('was restarted')))
})
