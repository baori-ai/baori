import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))

/** Runs the named tests of one packages/baori test file, which must all pass and be at least one. */
function proves(file: string, names: string): () => void {
  return () => {
    const args = ['--import', 'tsx', '--test', '--test-name-pattern', names, `test/${file}`]
    const env = { ...process.env }
    Reflect.deleteProperty(env, 'NODE_TEST_CONTEXT')
    const options = { cwd: join(root, 'packages/baori'), encoding: 'utf8' as const, env }
    const done = spawnSync(process.execPath, args, options)
    assert.equal(done.status, 0, `${file}:\n${done.stdout}${done.stderr}`)
    assert.doesNotMatch(done.stdout, /pass 0\b/u, file)
  }
}

const attacks = 'worker-sealed-attacks.test.ts'

void test(
  'AC-14: given a sealed tool that writes a forged reply for another pending call id to file descriptor 3, when the forged reply arrives, then the other call is not settled by it',
  proves(attacks, '^AC-14: |^FR-10: '),
)

void test(
  'AC-15: given a sealed tool that hooks process.nextTick or writes to the channel pipe, when a later call runs, then it hears no later /execute and cannot reach the read window',
  proves(attacks, '^AC-15: '),
)

void test("AC-16: given TD-01M6P9JT3S, when the run ends, then its file records that Node 25's permission model does not gate process.kill, it stays open on signals only, and a test pins that process.kill(process.ppid, 0) still succeeds from a sealed tool", () => {
  proves(attacks, '^AC-16: ')()
  const td = 'docs/instructions/tech-debt/TD-01M6P9JT3SZVSCS6E8EPN00PDK.md'
  const text = readFileSync(join(root, td), 'utf8')
  assert.match(text, /status: "open"/u)
  assert.match(text, /open on signals only/u)
  assert.match(
    text,
    /`process\.kill` is not gated by Node's permission model on any flag Node 25 has/u,
  )
})

void test(
  'AC-17: given a tool that calls a fake through this.connection(name), when the call runs, then the fake host answers with a promise of JSON, and a fake that returns a value that is not JSON fails the call with a clear sentence',
  proves('worker-fake-host.test.ts', '^AC-17: |^FR-9: '),
)

void test(
  'AC-18: given a baori.config.ts whose top level writes outside the project, when baori build runs, then the read is refused with ERR_ACCESS_DENIED and nothing is written',
  proves('config-sealed.test.ts', '^AC-18: |^FR-11: '),
)

void test(
  'AC-19: given a baori.config.ts that reads process.env.SOME_NAME, when baori build runs, then the build fails with the catalog code and the message names SOME_NAME',
  proves('config-sealed.test.ts', '^AC-19: |^FR-12: '),
)

void test(
  "AC-20: given a hostile agent file that forges the compile child's answer, when it forges a plan naming an undeclared tool, then the plan is refused, and when it forges a problem code the child cannot honestly give, then the build reports evaluator-stopped",
  proves('compile-child-forgery.test.ts', '^AC-20: |^TD-01M6XEVV1G: |^FR-13: '),
)
