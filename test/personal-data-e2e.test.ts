import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { after, before, test } from 'node:test'

import {
  bin,
  devHeaders,
  eventsUntil,
  startDev,
  stopLeftovers,
  triageCopy,
  type Dev,
} from './cli-harness.js'
import { finished } from './worker-harness.js'

/** The returning customer of the support triage desk, whose notes the desk keeps in memory. */
const customer = { kind: 'customer', id: 'C-21' }
const corrected = 'Asked about order A-1002, corrected by the person'

/** The keys a live run would read, left out so dev plays on fakes with no key. */
const live = /^(?:ANTHROPIC_|OPENAI_|MISTRAL_|BAORI_MEMORY_KEY|BAORI_KEY)/u

let dev: Dev
let api = ''

/** A key of the project made by baori key:create, holding the permission given. */
function keyHolding(name: string, permission: string): Record<string, string> {
  const made = spawnSync(process.execPath, [bin, 'key:create', name, '--can', permission], {
    cwd: dev.root,
    encoding: 'utf8',
  })
  assert.equal(made.status, 0, made.stderr)
  return { authorization: `Bearer ${made.stdout.trim().split('\n').at(-1) ?? ''}` }
}

const subjects = (
  action: string,
  body: unknown,
  headers: Record<string, string>,
): Promise<Response> =>
  fetch(`${api}/api/subjects/${action}`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...headers },
    body: JSON.stringify(body),
  })

before(async () => {
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !live.test(key)))
  dev = startDev({ cwd: triageCopy(), env, detached: true })
  await dev.serving()
  api = dev.value(/Run API: (\S+)\/api\/runs/u)
  const ticket = {
    id: 'T-11',
    subject: 'Where is my order?',
    body: 'My order has not arrived.',
    orderId: 'A-1002',
    customerId: customer.id,
  }
  const started = await fetch(`${api}/api/runs`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...devHeaders },
    body: JSON.stringify({ agent: 'triage', input: ticket }),
  })
  assert.equal(started.status, 202, await started.clone().text())
  const { runId } = (await started.json()) as { runId: string }
  await eventsUntil(`${api}/api/runs/${runId}/events`, finished)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
})

// @obligation AC-45
void test('on a fakes guard a key holding personal-data corrects a memory record about a subject', async () => {
  const shown = await subjects('show', customer, devHeaders)
  assert.equal(shown.status, 200, await shown.clone().text())
  const privacy = keyHolding('privacy', 'personal-data')
  const answer = await subjects(
    'correct',
    { ...customer, record: 'customer-notes.lastTopic', text: corrected },
    privacy,
  )
  assert.equal(answer.status, 200, await answer.clone().text())
  assert.deepEqual(await answer.json(), { corrected: 'customer-notes.lastTopic' })
  const again = await (await subjects('show', customer, privacy)).text()
  assert.ok(again.includes(corrected), again)
})

// @obligation AC-45
void test('on a fakes guard a key holding only operator gets the personal-data sentence with a 403', async () => {
  const operator = keyHolding('ops', 'operator')
  const answer = await subjects(
    'correct',
    { ...customer, record: 'customer-notes.lastTopic', text: corrected },
    operator,
  )
  assert.equal(answer.status, 403)
  assert.deepEqual(await answer.json(), {
    error:
      'showing, erasing or correcting a subject needs a key holding personal-data, a signed-in person approvers.json marks with personalData, or the dev key in fakes mode',
  })
})
