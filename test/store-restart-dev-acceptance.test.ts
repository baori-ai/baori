import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import {
  eventsUntil,
  keyed,
  printedCommand,
  startDev,
  stopLeftovers,
  throughShell,
  type Dev,
} from './cli-harness.js'
import { finished, type StreamEvent } from './worker-harness.js'

interface Row {
  readonly id: string
  readonly state: string
  readonly pendingApprovals: number
}

interface Pending {
  readonly id: string
  readonly runId: string
  readonly revision: number
}

const asked = (seen: readonly StreamEvent[]): boolean =>
  seen.some((event) => event.name === 'approval.requested')

const read = async <T>(url: string): Promise<T> => (await fetch(url, keyed)).json() as Promise<T>

/** Starts dev in its own group, so a stop reaches dev, the guard and the worker alike. */
const started = async (cwd?: string): Promise<Dev> => {
  const dev = startDev({ detached: true, ...(cwd === undefined ? {} : { cwd }) })
  await dev.serving()
  return dev
}

/** Stops dev, the guard and the worker with Ctrl+C and waits until dev has ended. */
const stopped = async (dev: Dev): Promise<void> => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  assert.deepEqual(await dev.ended, { code: 0, signal: null })
}

after(stopLeftovers)

void test('AC-7, AC-13: on the default embedded store a paused approval outlives a dev and guard restart and answering it finishes the run', async () => {
  const first = await started()
  const runs = first.value(/Run API: (\S+)/)
  const { runId } = JSON.parse(throughShell(printedCommand(first, '/api/runs'))) as {
    runId: string
  }
  await eventsUntil(`${runs}/${runId}/events`, asked)
  assert.ok(existsSync(join(first.root, 'storage/baori.db')), 'dev did not open the embedded store')
  await stopped(first)

  const second = await started(first.root)
  const listed = await read<{ runs: Row[] }>(second.value(/Run API: (\S+)/))
  const earlier = listed.runs.find((row) => row.id === runId)
  assert.equal(earlier?.state, 'waiting', JSON.stringify(listed.runs))
  assert.equal(earlier.pendingApprovals, 1)
  const waiting = await read<{ approvals: Pending[] }>(second.value(/Approvals: (\S+)/))
  const pending = waiting.approvals.find((approval) => approval.runId === runId)
  assert.ok(pending, JSON.stringify(waiting.approvals))

  const answer = printedCommand(second, '/api/approvals/<approvalId>')
    .replace('<approvalId>', pending.id)
    .replace('"by":"maya"', '"by":"sara"')
    .replace('<revision>', String(pending.revision))
  assert.equal((JSON.parse(throughShell(answer)) as { status: string }).status, 'approved')
  const events = await eventsUntil(`${second.value(/Run API: (\S+)/)}/${runId}/events`, finished)
  assert.equal(events.at(-1)?.type, 'RUN_FINISHED')
  assert.equal(events.at(-1)?.outcome, 'completed')
  const ended = await read<{ runs: Row[] }>(second.value(/Run API: (\S+)/))
  assert.equal(ended.runs.find((row) => row.id === runId)?.state, 'completed')
  await stopped(second)
})
