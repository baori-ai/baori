import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { DeploySetUpError, setUpServer, type SetUpOptions } from '../src/deploy.js'
import { address } from './ship/deploy-aws-image-facts.js'
import {
  fakePresence,
  goRuns,
  project,
  runtime,
  seen,
  type Seen,
} from './ship/first-policy-support.js'

const pkg = fileURLToPath(new URL('..', import.meta.url))
const policyPath = '.baori/trust/trust-policy.json'

function onFakes() {
  const p = project()
  const saw = seen()
  const options: SetUpOptions = {
    ...fakePresence(saw),
    target: 'server',
    to: address,
    presenceKey: p.keyFile,
    root: p.root,
    state: join(p.root, 'state.json'),
    fetch: runtime(saw, 201),
    say: p.io.out,
    warn: p.io.err,
  }
  return { p, saw, options }
}

const sentPolicy = (saw: Seen, at: number): { limits?: Record<string, number> } =>
  JSON.parse(readEnvelopePayload(saw.puts[at]?.body ?? Buffer.alloc(0))) as {
    limits?: Record<string, number>
  }

/** The policy payload inside the signed bundle that was sent. */
function readEnvelopePayload(bundle: Buffer): string {
  const text = bundle.toString('utf8')
  const found = /"payload"\s*:\s*"([^"]+)"/u.exec(text)
  return Buffer.from(found?.[1] ?? '', 'base64').toString('utf8')
}

// @obligation AC-1
// @obligation EA-01
void test('AC-1: the first policy carries the asked limits and the result says they were applied', async () => {
  const { p, saw, options } = onFakes()
  try {
    const result = await setUpServer(
      { ...options, limits: { maxEnvironments: 2, maxRunsPerDay: 50 } },
      goRuns(saw),
    )
    assert.equal(result.kind, 'enrolled')
    assert.equal('limitsApplied' in result && result.limitsApplied, true)
    const policy = sentPolicy(saw, 0)
    assert.deepEqual(policy.limits, { max_environments: 2, max_runs_per_day: 50 })
    assert.deepEqual(p.io.errors, [])
  } finally {
    p.drop()
  }
})

// @obligation AC-2
// @obligation EA-02
void test('AC-2: limits that are not whole numbers above zero are refused before anything is written', async () => {
  const bad = [
    { maxEnvironments: 0 },
    { maxEnvironments: -1 },
    { maxEnvironments: 1.5 },
    { maxEnvironments: '2' },
    {},
    { maxEnvironments: 1, maxRunsPerDay: 0 },
    null,
  ]
  for (const limits of bad) {
    const { p, saw, options } = onFakes()
    try {
      const error = await setUpServer({ ...options, limits: limits as never }, goRuns(saw)).catch(
        (e: unknown) => e,
      )
      assert.ok(error instanceof DeploySetUpError)
      assert.equal(error.code, 'deploy-bad-limits')
      assert.equal(error.failure, 'bad-limits')
      assert.equal(existsSync(join(p.root, policyPath)), false)
      assert.deepEqual([saw.go.length, saw.puts.length, saw.signs.count], [0, 0, 0])
    } finally {
      p.drop()
    }
  }
})

// @obligation AC-3
// @obligation EA-03
void test('AC-3: with no limits there is no limits block, no limitsApplied, and a held policy is sent unchanged', async () => {
  const { p, saw, options } = onFakes()
  try {
    const first = await setUpServer(options, goRuns(saw))
    assert.equal('limitsApplied' in first, false)
    assert.equal(sentPolicy(saw, 0).limits, undefined)
    const again = await setUpServer(options, goRuns(saw))
    assert.equal('limitsApplied' in again, false)
    assert.deepEqual(saw.puts[1]?.body, saw.puts[0]?.body)
    assert.deepEqual(p.io.errors, [])
  } finally {
    p.drop()
  }
})

// @obligation AC-4
// @obligation EA-04
void test('AC-4: a held policy with other limits is sent unchanged, limitsApplied is false and one warning names both', async () => {
  const { p, saw, options } = onFakes()
  try {
    await setUpServer(
      { ...options, limits: { maxEnvironments: 2, maxRunsPerDay: 50 } },
      goRuns(saw),
    )
    const differs = await setUpServer({ ...options, limits: { maxEnvironments: 3 } }, goRuns(saw))
    assert.equal('limitsApplied' in differs && differs.limitsApplied, false)
    assert.deepEqual(saw.puts[1]?.body, saw.puts[0]?.body)
    assert.equal(p.io.errors.length, 1)
    assert.match(p.io.errors[0] ?? '', /2 environments and 50 runs a day/u)
    assert.match(p.io.errors[0] ?? '', /3 environments/u)
    const equal = await setUpServer(
      { ...options, limits: { maxEnvironments: 2, maxRunsPerDay: 50 } },
      goRuns(saw),
    )
    assert.equal('limitsApplied' in equal && equal.limitsApplied, true)
    assert.equal(p.io.errors.length, 1)
  } finally {
    p.drop()
  }
})

// @obligation AC-4
// @obligation EA-04
void test('AC-4: a held policy with no limits, and a server holding another policy, both report limitsApplied false', async () => {
  const held = onFakes()
  try {
    await setUpServer(held.options, goRuns(held.saw))
    const result = await setUpServer(
      { ...held.options, limits: { maxEnvironments: 1 } },
      goRuns(held.saw),
    )
    assert.equal('limitsApplied' in result && result.limitsApplied, false)
    assert.match(held.p.io.errors[0] ?? '', /no limits/u)
  } finally {
    held.p.drop()
  }
  const other = onFakes()
  try {
    const result = await setUpServer(
      {
        ...other.options,
        limits: { maxEnvironments: 1 },
        fetch: runtime(other.saw, 409, '{"code":"first-policy-already-enrolled"}'),
      },
      goRuns(other.saw),
    )
    assert.equal(result.kind, 'already-enrolled')
    assert.equal('limitsApplied' in result && result.limitsApplied, false)
    assert.equal(other.p.io.errors.length, 1)
  } finally {
    other.p.drop()
  }
})

// @obligation AC-5
// @obligation EA-05
void test('AC-5: maxEnvironments alone leaves out max_runs_per_day, limits is typed as PolicyLimits, and api.md names limits', async () => {
  const { p, saw, options } = onFakes()
  try {
    await setUpServer({ ...options, limits: { maxEnvironments: 1 } }, goRuns(saw))
    assert.deepEqual(sentPolicy(saw, 0).limits, { max_environments: 1 })
  } finally {
    p.drop()
  }
  assert.match(
    readFileSync(join(pkg, 'src/deploy/set-up-options.ts'), 'utf8'),
    /readonly limits\?: PolicyLimits/u,
  )
  const api = readFileSync(join(pkg, 'api.md'), 'utf8')
  assert.match(api, /`limits`/u)
  assert.match(api, /`limitsApplied`/u)
})
