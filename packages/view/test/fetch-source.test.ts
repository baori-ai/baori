import assert from 'node:assert/strict'
import { test } from 'node:test'

import { devKey } from '@baori/contract'

import { fetchSource } from '../src/data/fetch-source.js'
import { DEV_KEY, bearer } from '../src/data/key.js'

const settle = async (): Promise<void> => {
  for (let turn = 0; turn < 50; turn += 1) await Promise.resolve()
}

const streamOf = (chunks: readonly string[]): ReadableStream<Uint8Array> =>
  new ReadableStream({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(new TextEncoder().encode(chunk))
      controller.close()
    },
  })

void test('FR-37: the view dev key is the contract dev key', () => {
  assert.equal(DEV_KEY, devKey)
  assert.deepEqual(bearer('k'), { authorization: 'Bearer k' })
})

void test('FR-37: a fetched stream sends the key, opens, gives each data frame and errs at its end', async () => {
  const seen: string[] = []
  const headers: unknown[] = []
  const source = fetchSource('/e', 'secret', (_url, init) => {
    headers.push(init.headers)
    const body = streamOf(['id: 1\ndata: {"a":1}\n\n: ping\n\nda', 'ta: {"b":2}\n\n'])
    return Promise.resolve(new Response(body, { status: 200 }))
  })
  source.onopen = () => seen.push('open')
  source.onmessage = ({ data }) => seen.push(data)
  source.onerror = () => seen.push('error')
  await settle()
  assert.deepEqual(seen, ['open', '{"a":1}', '{"b":2}', 'error'])
  assert.deepEqual(headers, [{ authorization: 'Bearer secret', accept: 'text/event-stream' }])
})

void test('FR-98: a refused stream errs, and a closed one says nothing more', async () => {
  const seen: string[] = []
  const refused = fetchSource('/e', 'k', () => Promise.resolve(new Response('{}', { status: 401 })))
  refused.onerror = () => seen.push('refused')
  const closed = fetchSource('/e', 'k', (_url, init) =>
    Promise.reject(Object.assign(new Error('aborted'), { aborted: init.signal?.aborted })),
  )
  closed.onerror = () => seen.push('closed')
  closed.close()
  await settle()
  assert.deepEqual(seen, ['refused'])
})
