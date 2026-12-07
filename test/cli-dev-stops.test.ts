import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { afterEach, test } from 'node:test'

import {
  isGone,
  pidsUnder,
  printedCommand,
  startDev,
  stopLeftovers,
  runPrinted,
  type Dev,
  type DevStart,
} from './cli-harness.js'
import { repoProject } from './cli-projects.js'

afterEach(stopLeftovers)

interface Up {
  readonly dev: Dev
  readonly pids: number[]
  readonly guard: number
  readonly sealed: number
  readonly scratch: string
}

/** The command a pid runs, or nothing when it ended after it was listed, as a short-lived child does. */
const commandOf = (pid: number): string => {
  try {
    return execFileSync('ps', ['-o', 'command=', '-p', String(pid)], { encoding: 'utf8' })
  } catch {
    return ''
  }
}

async function up(start: DevStart = {}): Promise<Up> {
  const dev = startDev(start)
  await dev.serving()
  const pids = pidsUnder(dev.child.pid ?? 0)
  const guard = pids.find((pid) => commandOf(pid).includes('guard serve'))
  const sealed = pids.find((pid) => commandOf(pid).includes('child-entry'))
  assert.ok(guard !== undefined && sealed !== undefined, String(pids))
  const scratch = /(\S*baori-dev-[^/\s]+)/.exec(commandOf(guard))?.[1] ?? ''
  return { dev, pids, guard, sealed, scratch }
}

async function expectClean({ dev, pids, scratch }: Up): Promise<void> {
  assert.deepEqual(await dev.ended, { code: 0, signal: null })
  assert.ok(pids.every(isGone), String(pids))
  assert.ok(!existsSync(scratch), scratch)
  assert.ok(!dev.lines().some((line) => line.includes('stopped on its own')))
}

void test('AC-10: a SIGINT to the CLI alone exits 0, and guard and sealed pids are gone by pid', async () => {
  const running = await up()
  running.dev.child.kill('SIGINT')
  await expectClean(running)
  assert.ok(isGone(running.guard) && isGone(running.sealed))
})

void test('AC-11: a SIGINT to the group of a detached dev exits 0 with no pid left', async () => {
  const running = await up({ detached: true })
  process.kill(-(running.dev.child.pid ?? 0), 'SIGINT')
  await expectClean(running)
})

for (const name of ['SIGHUP', 'SIGTERM'] as const) {
  void test(`AC-12: ${name} stops both and exits 0 with no pid left`, async () => {
    const running = await up()
    running.dev.child.kill(name)
    await expectClean(running)
  })
}

void test('AC-14: a second SIGINT during the stop leaves nothing and no crash', async () => {
  const running = await up()
  running.dev.child.kill('SIGINT')
  running.dev.child.kill('SIGINT')
  await expectClean(running)
})

void test('AC-14: a SIGINT during a run in flight or its fakes wait exits 0 with no crash', async () => {
  const running = await up()
  runPrinted(printedCommand(running.dev, '/api/runs'))
  running.dev.child.kill('SIGINT')
  await expectClean(running)
})

async function expectDied(running: Up, sentence: RegExp): Promise<void> {
  assert.deepEqual(await running.dev.ended, { code: 1, signal: null })
  const lines = running.dev.lines()
  assert.ok(
    lines.some((line) => sentence.test(line)),
    lines.join('\n'),
  )
  assert.ok(running.pids.every(isGone), String(running.pids))
  assert.ok(!existsSync(running.scratch))
}

void test('AC-15: the guard killed stops the worker, and dev exits 1 naming the guard', async () => {
  const running = await up()
  process.kill(running.guard, 'SIGKILL')
  await expectDied(running, /^The guard stopped on its own \(signal SIGKILL\)/)
})

for (const name of ['SIGKILL', 'SIGINT'] as const) {
  void test(`AC-15: the sealed process killed by ${name} alone exits 1 naming the worker`, async () => {
    const running = await up()
    process.kill(running.sealed, name)
    await expectDied(running, new RegExp(`^The worker stopped on its own \\(signal ${name}\\)`))
  })
}

void test('AC-28: a project with no samples and no refund agent names its agent with a marked spot', async () => {
  const project = repoProject()
  const running = await up({ cwd: project.root })
  const start = printedCommand(running.dev, '/api/runs')
  assert.ok(start.includes('{"agent":"solo","input":<input>}'), start)
  running.dev.child.kill('SIGINT')
  await expectClean(running)
  project.drop()
})

void test('AC-28: a sample failing the input schema does not stop dev, and the printed command says why', async () => {
  const project = repoProject()
  writeFileSync(join(project.root, 'app/agents/solo/samples.json'), '[{"wrong":true}]')
  const running = await up({ cwd: project.root })
  const answer = runPrinted(printedCommand(running.dev, '/api/runs'))
  assert.match(answer, /the input does not match the schema: .*word/)
  running.dev.child.kill('SIGINT')
  await expectClean(running)
  project.drop()
})
