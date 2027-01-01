import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createCorrectApi, guardCorrect } from '../src/data/learning/correct-api.js'

interface Sent {
  readonly url: string
  readonly body: unknown
}

const subject = { kind: 'customer', id: 'c-42' }
const record = { name: 'notes.topic', text: 'a refund' }

/** The API over a guard that gives one answer, with what it was sent. */
const over = (status: number, body: string) => {
  const sent: Sent[] = []
  const api = createCorrectApi((url, init) => {
    sent.push({ url, body: JSON.parse(init?.body as string) })
    return Promise.resolve(new Response(body, { status }))
  })
  return { api, sent }
}

void test('AC-143: only the texts of a person come back, each named by its memory and field', async () => {
  const records = [
    { memory: 'notes', fields: { topic: 'a refund', visits: 3 } },
    { memory: 'tags', fields: { all: ['vip'] } },
  ]
  const { api, sent } = over(200, JSON.stringify({ records }))
  assert.deepEqual(await api.show(subject), [record])
  assert.deepEqual(sent, [{ url: '/api/subjects/show', body: subject }])
})

void test('AC-143: an answer that holds no records is refused, never drawn', async () => {
  for (const body of ['{}', 'null', '7'])
    await assert.rejects(over(200, body).api.show(subject), /did not give the remembered records/u)
})

void test('AC-143: a correction names the text the person read, and says how it ended', async () => {
  const { api, sent } = over(200, '{}')
  assert.deepEqual(await api.correct({ subject, record, text: 'a shirt' }), { corrected: true })
  assert.deepEqual(sent, [
    {
      url: '/api/subjects/correct',
      body: { ...subject, record: 'notes.topic', text: 'a shirt', expected: 'a refund' },
    },
  ])
  const changed = over(409, JSON.stringify({ error: 'the record changed', current: 'a hat' }))
  assert.deepEqual(await changed.api.correct({ subject, record, text: 'a shirt' }), {
    current: 'a hat',
  })
})

void test('AC-143: any other refusal is thrown with the sentence of the guard', async () => {
  for (const [status, body, sentence] of [
    [409, JSON.stringify({ error: 'written at the same moment' }), /written at the same moment/u],
    [409, 'not json', /The guard answered 409/u],
    [403, JSON.stringify({ error: 'you may not', current: 'x' }), /you may not/u],
  ] as const)
    await assert.rejects(over(status, body).api.correct({ subject, record, text: 'b' }), sentence)
})

void test('AC-143: the page calls the guard that serves it', async (t) => {
  const calls: string[] = []
  t.mock.method(globalThis, 'fetch', (url: string) => {
    calls.push(url)
    return Promise.resolve(new Response('{"records":[]}'))
  })
  assert.deepEqual(await guardCorrect().show(subject), [])
  assert.deepEqual(calls, ['/api/subjects/show'])
})
