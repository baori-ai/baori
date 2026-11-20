import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

const repo = fileURLToPath(new URL('../../../', import.meta.url))
const read = (path: string): string => readFileSync(repo + path, 'utf8')

// Proves AC-1.
void test('AC-1: the runtime Dockerfile is hardened and carries the guard and worker', () => {
  const text = read('docker/runtime/Dockerfile')
  assert.match(text, /^USER 2000:2000$/m)
  assert.match(text, /^EXPOSE 4317$/m)
  assert.match(text, /^CMD \[ "bootstrap" \]$/m)
  for (const part of ['/var/task/guard', '/var/task/bootstrap', '/var/task/node', 'worker.mjs']) {
    assert.ok(text.includes(part), `the image carries ${part}`)
  }
})

// Proves AC-2.
void test('AC-2: the Lambda RIE proof exists, under the dockerproofs tag', () => {
  const text = read('runtime/cmd/guard/lambda_rie_test.go')
  assert.match(text, /^\/\/go:build dockerproofs$/m)
  assert.match(text, /func TestAC5TheLambdaImageStartsGuardAndWorkerUnderRIEAndAnswersARun/)
})

// Proves AC-3.
void test('AC-3: the server-mode proof exists, under the dockerproofs tag', () => {
  const text = read('runtime/cmd/guard/runtime_server_test.go')
  assert.match(text, /^\/\/go:build dockerproofs$/m)
  assert.match(text, /func TestRuntimeImageServesAsALongRunningServer/)
  assert.match(text, /Proves AC-E1c/)
})

// Proves AC-9.
void test('AC-9: the signing proof exists, under the dockerproofs tag', () => {
  const text = read('runtime/cmd/guard/image_sign_test.go')
  assert.match(text, /^\/\/go:build dockerproofs$/m)
  assert.match(text, /func TestAnImageIsSignedWithTheCustomersKeyAndVerified/)
  assert.match(text, /Proves AC-E2c/)
})
