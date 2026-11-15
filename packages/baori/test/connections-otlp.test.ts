import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkConnections, explain } from '@baori/contract'

import { compileConnections } from '../src/connections/compile-connections.js'
import type { ConnectionSpec } from '../src/connections/define-connections.js'
import { env, openConfig } from '../src/connections/env.js'

openConfig()

const file = 'config/connections.ts'
const traces = (url: string): ConnectionSpec => ({
  driver: 'otlp',
  url,
  headers: { authorization: env('LANGFUSE_AUTH') },
})

void test('AC-17: an otlp connection joins its collector host and reads its auth header through env only', () => {
  const compiled = compileConnections([
    { file, connection: 'traces', spec: traces('https://cloud.langfuse.com/api/public/otel') },
  ])
  const checked = checkConnections(compiled)
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  assert.deepEqual(compiled.connections.traces, {
    driver: 'otlp',
    settings: { headers: {}, url: 'https://cloud.langfuse.com/api/public/otel' },
    env: [{ setting: 'headers.authorization', key: 'LANGFUSE_AUTH', fallback: false }],
    hosts: ['cloud.langfuse.com'],
  })
})

void test('AC-21: a collector on this machine is named by its host, and a plain header value is refused', () => {
  const local = compileConnections([
    { file, connection: 'traces', spec: traces('http://localhost:4318') },
  ])
  assert.deepEqual(local.connections.traces?.hosts, ['localhost'])
  const plain = {
    driver: 'otlp',
    url: 'https://otlp.example.com',
    headers: { authorization: 'Basic c2VjcmV0' },
  } as unknown as ConnectionSpec
  assert.throws(() => compileConnections([{ file, connection: 'traces', spec: plain }]))
})
