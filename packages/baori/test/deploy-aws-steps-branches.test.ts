import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { test } from 'node:test'

import { fillByName } from '../src/worker/sealed/by-name.js'
import { BuildError } from '../src/errors/BuildError.js'
import {
  waitForBadWithin,
  waitForWithinLong,
  waitForWithinShort,
} from '../src/errors/wait/wait-for.js'
import { yamlOf, type YamlRefusal } from '../src/project/yaml-text.js'
import { signWith, verifyWith } from '../src/cli/build/image/cosign.js'
import { buildWith } from '../src/cli/build/image/docker.js'
import type { RunTool, ToolResult } from '../src/cli/build/image/run-tool.js'
import type { DeploySeams } from '../src/cli/deploy/deploy-command.js'
import { failed, payloadWithRuntime, step, type Steps } from '../src/cli/deploy/image/aws-steps.js'

// @obligation AC-20 AC-25

const secret = 'fake-registry-secret-value'
const image = { repository: 'repo.example/agent', digest: `sha256:${'c'.repeat(64)}` }
const runtime = `sha256:${'d'.repeat(64)}`

function stepsWith(seams: DeploySeams): Steps {
  return {
    seams,
    args: (more, withPolicy) => [withPolicy ? 'policy' : 'plain', ...more],
    secrets: [secret],
  }
}

const optionalOf = (payload: string): Record<string, string> =>
  (JSON.parse(payload) as { optional: Record<string, string> }).optional

void test('AC-25: a step with no deploy runner says there is none', async () => {
  await assert.rejects(step(stepsWith({}), ['--print-pin']), /no deploy runner/u)
})

void test('AC-25: a step hides a secret in the output and passes the policy only when asked', async () => {
  const calls: string[][] = []
  const seams: DeploySeams = {
    runDeploy: (args) => {
      calls.push([...args])
      return Promise.resolve({
        code: 0,
        stdout: JSON.stringify({
          ok: true,
          step: 'push',
          code: '',
          message: '',
          recover: '',
          digest: '',
          pushed: 'x',
        }),
        stderr: secret,
      })
    },
  }
  const said = await step(stepsWith(seams), ['--push'])
  assert.equal(said.pushed, 'x')
  await step(stepsWith(seams), ['--image'], true)
  assert.deepEqual(calls, [
    ['plain', '--push'],
    ['policy', '--image'],
  ])
})

void test('AC-25: a failed Go step names its step and code and hides the secret it printed', async () => {
  const seams: DeploySeams = {
    runDeploy: () =>
      Promise.resolve({
        code: 1,
        stdout: JSON.stringify({
          ok: false,
          step: 'push',
          code: 'push-denied',
          message: `denied ${secret}`,
          recover: 'Log in again.',
          digest: '',
        }),
        stderr: '',
      }),
  }
  await assert.rejects(step(stepsWith(seams), ['--push']), (error: Error) => {
    assert.match(error.message, /push-denied/u)
    assert.ok(!error.message.includes(secret))
    return true
  })
})

void test('AC-25: a failure from an Error and from a plain value is said with the secret hidden', () => {
  const steps = stepsWith({})
  const at = { step: 'build the agent image', code: 'image-build-failed' }
  const fromError = failed(steps, at, new Error(`broke with ${secret}`))
  const fromValue = failed(steps, at, `text ${secret}`)
  for (const error of [fromError, fromValue]) {
    assert.match(error.message, /image-build-failed/u)
    assert.ok(!error.message.includes(secret))
  }
})

void test('AC-25: a payload without a migration binds only the runtime digest', () => {
  assert.deepEqual(optionalOf(payloadWithRuntime(image, runtime)), {
    'baori.runtime-digest': runtime,
  })
})

void test('AC-25: a payload with a migration binds its level and breaking marker beside the runtime digest', () => {
  assert.deepEqual(optionalOf(payloadWithRuntime(image, runtime, { level: 4, breaking: true })), {
    'baori.runtime-digest': runtime,
    'baori.migration-level': '4',
    'baori.migration-breaking': 'true',
  })
})

const said = (code: number, stdout = '', stderr = ''): ToolResult => ({ code, stdout, stderr })
const runs =
  (...results: (ToolResult | Error)[]): RunTool =>
  () => {
    const next = results.shift() ?? said(0)
    return next instanceof Error ? Promise.reject(next) : Promise.resolve(next)
  }
const request = { contextDir: tmpdir(), dockerfileText: 'FROM scratch\n', tag: 'repo.example/a:t' }

void test('AC-25: a docker build reads the size and id of the built image', async () => {
  const built = await buildWith(runs(said(0), said(0, '2048::sha256:abc\n')))(request)
  assert.deepEqual(built, { tag: request.tag, digest: 'sha256:abc', bytes: 2048 })
})

void test('AC-25: a docker build with an unreadable inspect answer gives an empty digest and no bytes', async () => {
  const built = await buildWith(runs(said(0), said(0, '')))(request)
  assert.equal(built.digest, '')
  assert.equal(built.bytes, 0)
})

void test('AC-25: a docker build that fails and an inspect that fails each say what docker said', async () => {
  await assert.rejects(
    buildWith(runs(said(1, '', 'no space\n')))(request),
    /docker build failed: no space/u,
  )
  await assert.rejects(
    buildWith(runs(said(0), said(1, '', 'gone\n')))(request),
    /reading the built image: gone/u,
  )
})

void test('AC-25: signing gives the bundle cosign wrote and hides the key path when cosign fails', async () => {
  const signed = signWith((_name, run) => {
    writeFileSync(run.args[run.args.indexOf('--bundle') + 1] ?? '', 'fake-bundle')
    return Promise.resolve(said(0))
  })
  assert.equal(await signed({ digest: 'd', keyPath: '/keys/cosign.key' }), 'fake-bundle')
  await assert.rejects(
    signWith(runs(said(1, '', 'bad /keys/cosign.key')))({
      digest: 'd',
      keyPath: '/keys/cosign.key',
    }),
    (error: Error) => {
      assert.match(error.message, /cosign sign-blob failed: bad \[key file\]/u)
      return true
    },
  )
})

void test('AC-25: verifying says true on success, false when cosign refuses, and throws for any other failure', async () => {
  const check = { digest: 'd', keyPath: '/keys/cosign.pub', signature: 'fake' }
  assert.equal(await verifyWith(runs(said(0)))(check), true)
  assert.equal(await verifyWith(runs(said(0)))({ ...check, form: 'base64' }), true)
  assert.equal(
    await verifyWith(runs(said(1, '', 'Error: invalid signature when validating')))(check),
    false,
  )
  await assert.rejects(
    verifyWith(runs(said(1, '', 'boom at /keys/cosign.pub')))(check),
    /cosign verify-blob failed: boom at \[key file\]/u,
  )
  await assert.rejects(
    verifyWith(runs(new Error('not on PATH')))(check),
    /cosign could not be run: not on PATH/u,
  )
  await assert.rejects(verifyWith(runs(new Error('x')))(check), /cosign could not be run/u)
})

const where = { cls: 'Refund', title: 'Wait for the bank', key: 'bank', line: 4, flow: 'Refund' }

void test('AC-25: a waitFor refusal names the value, the line and the fix', () => {
  assert.match(waitForBadWithin(where, 'soon').message, /within = "soon".*'30s', '24h' or '7d'/u)
  assert.match(waitForWithinShort(where, '5s', 30).message, /under the park threshold of 30s/u)
  assert.match(waitForWithinLong(where, '400d').message, /more than 365 days/u)
  assert.ok(waitForBadWithin(where, 1) instanceof BuildError)
})

void test('AC-25: the fields of a schema are filled by name from the reads, and a missing value or schema fills nothing', () => {
  const schema = { properties: { order: {}, total: {}, note: {} } }
  const context = { shop: { order: 7, total: 0 }, note: undefined, direct: 1 }
  assert.deepEqual(fillByName(schema, ['shop.order', 'shop.total', 'note'], context), {
    order: 7,
    total: 0,
  })
  assert.deepEqual(fillByName(schema, ['shop.order'], { shop: 'text' }), {})
  assert.deepEqual(fillByName(schema, [], context), {})
  assert.deepEqual(fillByName(undefined, ['x'], context), {})
  assert.deepEqual(fillByName({ properties: 5 }, ['x'], context), {})
  assert.deepEqual(fillByName({}, ['x'], context), {})
})

void test('AC-25: YAML is read to a value, and a parse error, a bad alias and a parser crash are each refused with the place or name', () => {
  const refuse = ((problem: string) => new Error(problem)) as unknown as YamlRefusal
  assert.deepEqual(yamlOf('a: 1\nb: [x]\n', refuse), { a: 1, b: ['x'] })
  assert.throws(
    () => yamlOf('a: [1\n', refuse),
    /it does not parse as YAML at line \d+, column \d+/u,
  )
  assert.throws(() => yamlOf('a: *missing\n', refuse), /does not parse as YAML at line 1/u)
  assert.throws(
    () => yamlOf(undefined as unknown as string, refuse),
    /could not be read as YAML: the parser stopped with a \w+Error/u,
  )
})
