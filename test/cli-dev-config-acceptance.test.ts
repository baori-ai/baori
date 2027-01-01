import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import {
  eventsUntil,
  keyed,
  printedCommand,
  runPrinted,
  startDev,
  stopLeftovers,
  type Dev,
} from './cli-harness.js'
import { finished, type StreamEvent } from './worker-harness.js'

after(stopLeftovers)

const asked = (seen: readonly StreamEvent[]): boolean =>
  seen.some((event) => event.name === 'approval.requested')

const change = (dev: Dev, file: string, [from, to]: readonly [string, string]): void => {
  const path = join(dev.root, file)
  const text = readFileSync(path, 'utf8')
  assert.ok(text.includes(from), `${file} holds ${from}`)
  writeFileSync(path, text.replace(from, to))
}

const startRun = (dev: Dev): string =>
  (JSON.parse(runPrinted(printedCommand(dev, '/api/runs'))) as { runId: string }).runId

void test('AC-17: an edit under config/ rebuilds on its own, and the next approval takes the new approver', async () => {
  const dev = startDev({ detached: true })
  await dev.serving()
  change(dev, 'config/approvers.ts', ['sara:', 'nora:'])
  await dev.waitFor('Rebuilt: the guard started again on the new config')
  const runId = startRun(dev)
  await eventsUntil(`${dev.value(/Run API: (\S+)/)}/${runId}/events`, asked)
  const listed = (await (await fetch(dev.value(/Approvals: (\S+)/), keyed)).json()) as {
    approvals: { id: string; runId: string; revision: number }[]
  }
  const pending = listed.approvals.find((approval) => approval.runId === runId)
  assert.ok(pending)
  const answer = printedCommand(dev, '/api/approvals/<approvalId>')
    .replace('<approvalId>', pending.id)
    .replace('<approver>', 'nora')
    .replace('<revision>', String(pending.revision))
  assert.equal((JSON.parse(runPrinted(answer)) as { status: string }).status, 'approved')
  const events = await eventsUntil(`${dev.value(/Run API: (\S+)/)}/${runId}/events`, finished)
  assert.equal(events.at(-1)?.outcome, 'completed')
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  assert.deepEqual(await dev.ended, { code: 0, signal: null })
})

void test('AC-17: an edit under entries/ and one in baori.config.ts each land without a build typed by hand', async () => {
  const dev = startDev({ detached: true })
  await dev.serving()
  change(dev, 'baori.config.ts', ['com.acme', 'com.acme.shoes'])
  await dev.waitFor('Rebuilt: new runs use the new plans')
  const plan = readFileSync(join(dev.root, '.baori/plans/refund.json'), 'utf8')
  assert.match(plan, /"namespace": "com\.acme\.shoes"/u)
  change(dev, 'entries/agents.ts', ["'/order-status'", "'/order-state'"])
  await dev.waitFor('/order-state')
  const url = `${dev.value(/View: (\S+)\//)}/order-state`
  assert.notEqual((await fetch(url, { method: 'POST', body: '{}' })).status, 404)
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  assert.deepEqual(await dev.ended, { code: 0, signal: null })
})
