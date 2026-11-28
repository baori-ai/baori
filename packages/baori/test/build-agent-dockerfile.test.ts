import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  agentDockerfile,
  defaultImagePort,
  defaultRuntimeImage,
} from '../src/cli/build/image/dockerfile.js'

const text = agentDockerfile({ runtimeImage: defaultRuntimeImage, port: defaultImagePort })

void test('the agent image is FROM the runtime image', () => {
  assert.match(text, new RegExp(`^FROM ${defaultRuntimeImage}`, 'm'))
})

void test('it copies the compiled plans and entries', () => {
  assert.match(text, /COPY \.baori\/plans \/var\/task\/plans/)
  assert.match(text, /COPY \.baori\/entries\.json/)
})

// Proves AC-6.
void test('AC-6: it declares a non-root user and one exposed port', () => {
  assert.match(text, /^USER 2000:2000$/m)
  assert.equal(text.match(/^EXPOSE /gm)?.length, 1)
  assert.match(text, new RegExp(`^EXPOSE ${String(defaultImagePort)}$`, 'm'))
})

void test('it adds no build-time network step', () => {
  assert.doesNotMatch(text, /^RUN /m)
})

void test('a named runtime image and port are used', () => {
  const named = agentDockerfile({ runtimeImage: 'registry.example/baori-runtime:2', port: 8080 })
  assert.match(named, /^FROM registry\.example\/baori-runtime:2$/m)
  assert.match(named, /^EXPOSE 8080$/m)
})

// @obligation AC-7
void test('AC-7: a declared store copies the store choice and connections where the bootstrap reads them', () => {
  const stored = agentDockerfile({
    runtimeImage: defaultRuntimeImage,
    port: defaultImagePort,
    store: true,
  })
  assert.deepEqual(stored.split('\n').slice(1, 6), [
    'COPY .baori/plans /var/task/plans',
    'COPY .baori/entries.json /var/task/entries.json',
    'COPY .baori/tools.json /var/task/tools.json',
    'COPY .baori/store.json /var/task/store.json',
    'COPY .baori/connections.json /var/task/connections.json',
  ])
  assert.doesNotMatch(text, /store\.json|connections\.json/)
})
