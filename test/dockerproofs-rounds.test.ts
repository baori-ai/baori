// @obligation AC-12
// The Docker proofs run every package but the connector first, then the connector alone, and report both rounds.
import assert from 'node:assert/strict'
import { test } from 'node:test'

interface Result {
  status: number
  failed: string[]
}
type GoTest = (args: string[], options: object) => Promise<Result>
type List = () => { status: number; stdout: string; stderr: string }

const roundsPath = '../scripts/dockerproofs-rounds.mjs'
const { ALONE, proofRun } = (await import(roundsPath)) as {
  ALONE: string
  proofRun: (args: {
    goTest: GoTest
    flags: string[]
    jobs: string
    options: object
    env?: Record<string, string>
    list?: List
  }) => Promise<Result>
}

const flags = ['test', '-race', '-tags', 'dockerproofs', '-count=1', '-p=2', '-timeout', '45m']
const listed: List = () => ({
  status: 0,
  stdout: `github.com/baori-ai/baori/runtime/cmd/awspolicy\n${ALONE}\ngithub.com/baori-ai/baori/runtime/cmd/guard\n`,
  stderr: '',
})

function recorder(results: Result[]): { calls: string[][]; goTest: GoTest } {
  const calls: string[][] = []
  const goTest: GoTest = (args) => {
    calls.push(args)
    return Promise.resolve(results.shift() ?? { status: 0, failed: [] })
  }
  return { calls, goTest }
}

void test('AC-12: every package but the connector runs at the set width, then the connector alone at -p=1', async () => {
  const { calls, goTest } = recorder([])
  const result = await proofRun({ goTest, flags, jobs: '-p=2', options: {}, env: {}, list: listed })
  assert.equal(calls.length, 2)
  assert.deepEqual(calls[0]?.slice(-2), [
    'github.com/baori-ai/baori/runtime/cmd/awspolicy',
    'github.com/baori-ai/baori/runtime/cmd/guard',
  ])
  const [rest = [], alone = []] = calls
  assert.ok(rest.includes('-p=2') && !rest.includes(ALONE))
  assert.deepEqual(calls[1]?.slice(-1), [ALONE])
  assert.ok(alone.includes('-p=1') && !alone.includes('-p=2'))
  assert.deepEqual(result, { status: 0, failed: [] })
})

void test('AC-12: a failure in either round fails the run and both rounds report what failed', async () => {
  const { goTest } = recorder([
    { status: 1, failed: ['--- FAIL: TestA'] },
    { status: 0, failed: [] },
  ])
  const first = await proofRun({ goTest, flags, jobs: '-p=2', options: {}, env: {}, list: listed })
  assert.deepEqual(first, { status: 1, failed: ['--- FAIL: TestA'] })
  const late = recorder([
    { status: 0, failed: [] },
    { status: 1, failed: ['--- FAIL: TestConnector'] },
  ])
  const second = await proofRun({
    goTest: late.goTest,
    flags,
    jobs: '-p=2',
    options: {},
    env: {},
    list: listed,
  })
  assert.deepEqual(second, { status: 1, failed: ['--- FAIL: TestConnector'] })
})

void test('AC-12: one proof by name or path still runs alone and verbose, in one go test', async () => {
  const { calls, goTest } = recorder([])
  await proofRun({
    goTest,
    flags,
    jobs: '-p=2',
    options: {},
    env: { BAORI_DOCKERPROOFS_RUN: 'TestX' },
    list: listed,
  })
  assert.deepEqual(calls, [[...flags, '-v', '-run', 'TestX', './...']])
  const path = recorder([])
  await proofRun({
    goTest: path.goTest,
    flags,
    jobs: '-p=2',
    options: {},
    env: { BAORI_DOCKERPROOFS_PATH: './cmd/connector/' },
    list: listed,
  })
  assert.deepEqual(path.calls, [[...flags, './cmd/connector/']])
})

void test('AC-12: a failed package list stops the run with go list output', async () => {
  const { goTest } = recorder([])
  const broken: List = () => ({ status: 1, stdout: '', stderr: 'no Go files' })
  await assert.rejects(
    proofRun({ goTest, flags, jobs: '-p=2', options: {}, env: {}, list: broken }),
    /go list failed: no Go files/,
  )
})
