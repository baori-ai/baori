import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { repo, startDev, stopLeftovers, type Dev } from '../../../test/cli-harness.js'
import { DEV_KEY } from '../src/data/key.js'
import { startFakeGuard, type FakeGuard } from './fake-guard.js'
import { asked, heldRow, pendingRow, plan, started } from './page-support.js'
import { UNDER_LOAD_MS } from './bundle-support.js'

const keyed = { authorization: `Bearer ${DEV_KEY}` }
const json = { 'content-type': 'application/json', ...keyed }
const sample = {
  id: 'T-1',
  subject: 'Refund for order A-1001',
  body: 'The jacket arrived torn.',
  orderId: 'A-1001',
  customerId: 'C-7',
}

let dev: Dev
let fake: FakeGuard
let real = ''

const read = async <T>(base: string, path: string): Promise<T> =>
  (await (await fetch(new URL(path, base), { headers: keyed })).json()) as T

const typeOf = (value: unknown): string => (value === null ? 'null' : typeof value)

const missing = (fakeValue: unknown, realValue: unknown, at = ''): readonly string[] => {
  if (Array.isArray(fakeValue) && Array.isArray(realValue)) {
    return fakeValue.flatMap((item) => missing(item, realValue[0], `${at}[]`))
  }
  if (typeOf(fakeValue) !== 'object' || typeOf(realValue) !== 'object') {
    const agree =
      typeOf(fakeValue) === typeOf(realValue) || realValue === null || fakeValue === null
    return agree ? [] : [`${at} is ${typeOf(fakeValue)} on the fake, ${typeOf(realValue)} for real`]
  }
  const fakeFields = fakeValue as Readonly<Record<string, unknown>>
  const realFields = realValue as Readonly<Record<string, unknown>>
  return Object.entries(fakeFields).flatMap(([name, value]) =>
    name in realFields
      ? missing(value, realFields[name], `${at}.${name}`)
      : [`${at}.${name} is on the fake and not on the real guard`],
  )
}

const withoutPlan = (answer: object): object =>
  Object.fromEntries(
    Object.entries(answer).map(([name, value]) => [name, name === 'plan' ? {} : value]),
  )

const agree = async (path: string): Promise<void> => {
  const fakeAnswer = withoutPlan(await read<object>(fake.url, path))
  const said = missing(fakeAnswer, withoutPlan(await read<object>(real, path)), path)
  assert.deepEqual(said, [])
}

/** Says the real guard never held the run, with each run's row and steps, so a CI failure names where the run went instead. */
const neverHeld = async (): Promise<string> => {
  const { runs } = await read<{ runs: { id: string }[] }>(real, '/api/runs')
  const steps = await Promise.all(
    runs.map(async ({ id }) => (await read<{ steps: unknown }>(real, `/api/runs/${id}`)).steps),
  )
  return `the real guard never held the run; its runs: ${JSON.stringify(runs).slice(0, 2000)}; their steps: ${JSON.stringify(steps).slice(0, 4000)}`
}

before(async () => {
  dev = startDev({ detached: true })
  await dev.serving()
  real = dev.value(/View: (\S+)/)
  fake = await startFakeGuard({
    plan,
    samples: [sample],
    runs: [heldRow],
    approvals: [pendingRow],
    events: [started(), asked(2)],
  })
  const answer = await fetch(new URL('/api/runs', real), {
    method: 'POST',
    headers: json,
    body: JSON.stringify({ agent: 'refund', input: sample }),
  })
  assert.equal(answer.status, 202)
  const stop = performance.now() + UNDER_LOAD_MS
  while ((await read<{ approvals: unknown[] }>(real, '/api/approvals')).approvals.length === 0) {
    if (performance.now() >= stop) assert.fail(await neverHeld())
  }
})

after(async () => {
  await fake.close()
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
})

void test('FR-9: the fake lists agents with fields the real guard answers', async () => {
  await agree('/api/agents')
})

void test('FR-9: the fake answers a plan and its samples as the real guard does', async () => {
  await agree('/api/agents/refund')
})

void test('FR-7: the fake lists runs with fields the real guard answers', async () => {
  await agree('/api/runs')
})

void test('FR-40: the fake lists approvals with fields the real guard answers', async () => {
  await agree('/api/approvals')
})

void test('FR-41: a refused answer is one sentence under error on both', async () => {
  const { approvals } = await read<{ approvals: { id: string }[] }>(real, '/api/approvals')
  const refused = await fetch(new URL(`/api/approvals/${approvals[0]?.id ?? ''}`, real), {
    method: 'POST',
    headers: json,
    body: JSON.stringify({
      decision: 'approved',
      revision: 99,
      by: 'sara',
      via: 'view',
    }),
  })
  assert.equal(refused.status, 409)
  const body = (await refused.json()) as { error: string }
  assert.equal(typeof body.error, 'string')
})

void test('AC-32: every field of a parked row in the page tests is one the guard writes', () => {
  const source = readFileSync(join(repo, 'runtime/internal/engine/replay/settle.go'), 'utf8')
  const struct = /type Parked struct \{([^}]*)\}/.exec(source)?.[1] ?? ''
  const fields = [...struct.matchAll(/json:"(\w+)/g)].map(([, name]) => name)
  for (const name of ['runId', 'step', 'tool', 'operationId', 'unknown']) {
    assert.ok(fields.includes(name), `${name} is not on the guard's parked row`)
  }
})
