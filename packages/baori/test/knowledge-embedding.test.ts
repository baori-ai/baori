import assert from 'node:assert/strict'
import { test } from 'node:test'

import { BuildError } from '../src/errors/BuildError.js'
import { compilePinned } from './__fixtures__/knowledge-support.js'

void test('AC-17: a set pinned to a declared embedding model compiles it with its size and price', () => {
  const models = compilePinned({ embedding: 'openai:text-embedding-3-small' })
  assert.deepEqual(models.embeddings, {
    'openai:text-embedding-3-small': {
      driver: 'openai',
      connection: 'openai',
      model: 'text-embedding-3-small',
      dimensions: 1536,
      price: { in: 0.02, currency: 'USD' },
    },
  })
  assert.equal(compilePinned({}).embeddings, undefined)
})

void test('AC-17: an embedding model no installed driver declares is refused with a sentence', () => {
  for (const embedding of ['openai:text-embedding-ada-002', 'nowhere:model'])
    assert.throws(
      () => compilePinned({ embedding }),
      (error: unknown) =>
        error instanceof BuildError &&
        error.code === 'embedding-undeclared' &&
        error.message.includes(embedding),
    )
})

void test('AC-38: model shaping compiles with a listed model list and an unknown list is refused', () => {
  assert.doesNotThrow(() => compilePinned({ modelShaping: true, shapingModels: 'cheap' }))
  assert.throws(
    () => compilePinned({ modelShaping: true, shapingModels: 'summaries' }),
    (error: unknown) =>
      error instanceof BuildError &&
      error.code === 'shaping-unknown-list' &&
      error.message.includes('summaries'),
  )
})
