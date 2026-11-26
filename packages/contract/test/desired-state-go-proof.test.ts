import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const desired = fileURLToPath(
  new URL('../../../runtime/internal/egret/desired.go', import.meta.url),
)

// @obligation AC-8
void test('AC-8: the Go TrustPolicyRef has exactly Digest and Sequence and no Envelope', () => {
  const source = readFileSync(desired, 'utf8')
  const body = /type TrustPolicyRef struct \{([^}]*)\}/u.exec(source)?.[1]
  assert.ok(body !== undefined, 'desired.go declares TrustPolicyRef')
  const fields = body
    .split('\n')
    .map((line) => line.trim().split(/\s+/u))
    .filter((parts) => parts[0] !== undefined && parts[0] !== '')
    .map(([name, type, tag]) => [name, type, tag])
  assert.deepEqual(fields, [
    ['Digest', 'string', '`json:"digest"`'],
    ['Sequence', 'int64', '`json:"sequence"`'],
  ])
})
