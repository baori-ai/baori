import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs'
import { join, relative } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { compileAgent } from 'baori'
import { connectorSuite } from 'baori/connector'
import { startWorker, type RunningWorker } from 'baori/worker'

import Calendar from './fixtures/calendar/app/agents/calendar/Calendar.js'

const fixture = fileURLToPath(new URL('fixtures/calendar', import.meta.url))
const storage = fileURLToPath(new URL('../../storage', import.meta.url))
const written = /^(?:\.baori|storage|node_modules)(?:\/|$)/u
let demo: string
const bin = fileURLToPath(import.meta.resolve('baori').replace(/\/dist\/.*$/u, '/bin/baori.js'))
let worker: RunningWorker

connectorSuite(
  fileURLToPath(new URL('../../../../../packages/connector-google-workspace', import.meta.url)),
)

before(async () => {
  mkdirSync(storage, { recursive: true })
  demo = mkdtempSync(join(storage, 'calendar-'))
  cpSync(fixture, demo, {
    recursive: true,
    filter: (path) => !written.test(relative(fixture, path)),
  })
  const built = spawnSync(process.execPath, [bin, 'build'], { cwd: demo, encoding: 'utf8' })
  assert.equal(built.status, 0, built.stderr)
  const plan = await compileAgent({ root: demo, agent: 'calendar' })
  worker = await startWorker({ root: demo, plan, port: 0 })
})

after(async () => {
  await worker.stop()
  rmSync(demo, { recursive: true, force: true })
})

async function readAs(person?: string): Promise<Record<string, unknown>> {
  const answer = await fetch(`${worker.url}/execute`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({
      agent: 'calendar',
      path: 'listEvents',
      input: {},
      context: {},
      attempt: 1,
      ...(person !== undefined && { person }),
    }),
  })
  return (await answer.json()) as Record<string, unknown>
}

const summaries = (answer: Record<string, unknown>): string[] =>
  (answer.output as { items: { summary: string }[] }).items.map((event) => event.summary)

void test('the calendar demo agent reads the calendar of the person who runs it', () => {
  assert.equal(new Calendar().title, 'Read my calendar')
})

void test('AC-8: two end users signed in on fakes each read only their own calendar', async () => {
  assert.deepEqual(summaries(await readAs('ann')), ['Ann: supplier call'])
  assert.deepEqual(summaries(await readAs('bob')), ['Bob: stock count', 'Bob: returns review'])
  assert.equal((await readAs('ann')).source, 'fake')
})

void test('AC-57: a run with no signed-in person is refused with the sentence naming baori connect', async () => {
  const answer = await readAs()
  const error = answer.error as { message: string }
  assert.match(
    error.message,
    /^connection calendar needs a person to sign in before it can be used/u,
  )
  assert.match(error.message, /baori connect calendar --as <person>/u)
})
