import assert from 'node:assert/strict'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkTrustPolicy } from '@baori/contract'
import { dsseBundleOf, signEnvelopeWith } from '@baori/contract/signing'
import { buildPolicy } from '@baori/signer'

import { deployCommand } from '../src/cli/deploy/deploy-command.js'
import { deployFlagsOf } from '../src/cli/deploy/deploy-flags.js'
import {
  fakePresence,
  goRuns,
  project,
  runtime,
  seen,
  type Project,
} from './ship/first-policy-support.js'

const policyType = 'application/vnd.baori.trust-policy.v1+json'
const address = 'http://127.0.0.1:8443'
const argsOf = (p: Project, ...more: string[]): string[] => [
  '--target',
  'server',
  '--to',
  address,
  '--presence-key',
  p.keyFile,
  '--state',
  join(p.root, 'state.json'),
  ...more,
]
const printed = (p: Project): string => [...p.io.lines, ...p.io.errors].join('\n')
const flagIndex = (args: readonly string[], name: string): string =>
  args[args.indexOf(name) + 1] ?? ''

// @obligation AC-1
// @obligation EF-05
void test('EF-05 AC-1: deploy builds the first policy, gives Go only its digest and sends the signed policy once', async () => {
  const p = project()
  try {
    const saw = seen()
    const seams = {
      ...fakePresence(saw),
      runDeploy: goRuns(saw),
      fetch: runtime(saw, 201),
    }
    assert.equal(
      await deployCommand(deployFlagsOf(argsOf(p).concat('deploy').slice(0, -1)), p.io, seams),
      0,
    )
    const [put] = saw.puts
    assert.ok(put !== undefined)
    const digest = flagIndex(saw.go[0] ?? [], '--first-policy-digest')
    assert.match(digest, /^sha256:[0-9a-f]{64}$/u)
    assert.equal(put.url, `${address}/_baori/v1/policies/${digest}`)
    assert.equal(put.type, 'application/vnd.dev.sigstore.bundle.v0.3+json')
    assert.equal(saw.signs.count, 1)
    const goArgs = (saw.go[0] ?? []).join(' ')
    assert.ok(
      !goArgs.includes('BEGIN') && !goArgs.includes(put.body.toString('base64').slice(0, 40)),
    )
    for (const gone of ['--image', '--payload', '--signature'])
      assert.ok(!(saw.go[0] ?? []).includes(gone))
    assert.ok(existsSync(join(p.root, '.baori/trust/trust-policy.json')))
    assert.ok(!printed(p).includes(put.body.toString('utf8').slice(0, 40)))
    assert.match(printed(p), /stored trust policy sequence 1/u)
  } finally {
    p.drop()
  }
})

// @obligation AC-39
// @obligation EF-05
void test('EF-05 AC-5 AC-39: a failed policy upload names the rerun command, and the rerun sends the same policy with no new signature', async () => {
  const p = project()
  try {
    const saw = seen()
    const base = { ...fakePresence(saw), runDeploy: goRuns(saw) }
    await assert.rejects(
      deployCommand(deployFlagsOf(argsOf(p)), p.io, { ...base, fetch: runtime(saw, 'down') }),
      (error: Error) =>
        error.message.includes('first-policy-not-sent') &&
        error.message.includes(
          `baori deploy --target server --environment production --to ${address}`,
        ),
    )
    const first = readFileSync(join(p.root, '.baori/trust/trust-policy.json'))
    assert.equal(
      await deployCommand(deployFlagsOf(argsOf(p)), p.io, { ...base, fetch: runtime(saw, 201) }),
      0,
    )
    assert.equal(saw.signs.count, 1)
    assert.equal(
      saw.go[0]?.[saw.go[0].indexOf('--first-policy-digest') + 1],
      saw.go[1]?.[saw.go[1].indexOf('--first-policy-digest') + 1],
    )
    assert.deepEqual(readFileSync(join(p.root, '.baori/trust/trust-policy.json')), first)
    assert.equal(saw.puts.length, 1)
  } finally {
    p.drop()
  }
})

// @obligation AC-5
// @obligation EF-05
void test('EF-05 AC-5: the printed rerun command quotes a state path with a space so it pastes as one command', async () => {
  const p = project()
  try {
    const saw = seen()
    const args = argsOf(p)
    const state = join(p.root, "my state's folder", 'state.json')
    args[args.indexOf('--state') + 1] = state
    await assert.rejects(
      deployCommand(deployFlagsOf(args), p.io, {
        ...fakePresence(saw),
        runDeploy: goRuns(saw),
        fetch: runtime(saw, 'down'),
      }),
      (error: Error) =>
        error.message.includes(`--state '${state.replaceAll("'", `'\\''`)}'`) &&
        error.message.includes(`--to ${address}`),
    )
  } finally {
    p.drop()
  }
})

// @obligation AC-33
// @obligation EF-05
void test('EF-05 AC-33: when the runtime already holds a policy deploy only updates the runtime and keeps no new policy', async () => {
  const p = project()
  try {
    const saw = seen()
    const body = JSON.stringify({ code: 'first-policy-already-enrolled' })
    const seams = { ...fakePresence(saw), runDeploy: goRuns(saw), fetch: runtime(saw, 409, body) }
    assert.equal(await deployCommand(deployFlagsOf(argsOf(p)), p.io, seams), 0)
    assert.match(printed(p), /already holds a trust policy, so only the runtime was updated/u)
    assert.ok(!existsSync(join(p.root, '.baori/trust/trust-policy.json')))
  } finally {
    p.drop()
  }
})

// @obligation AC-33
// @obligation EF-05
void test('EF-05 AC-33: a later deploy with a changed policy on this laptop sends no first policy at all', async () => {
  const p = project()
  try {
    const saw = seen()
    const base = { ...fakePresence(saw), runDeploy: goRuns(saw) }
    await deployCommand(deployFlagsOf(argsOf(p)), p.io, { ...base, fetch: runtime(saw, 201) })
    const file = join(p.root, '.baori/trust/trust-policy.json')
    const first = checkTrustPolicy(JSON.parse(readFileSync(file, 'utf8')))
    assert.ok(first.ok)
    const key = first.value.keys[0]
    assert.ok(key !== undefined)
    const { policy } = buildPolicy({
      project: first.value.project,
      previous: first.value,
      environments: [{ name: 'test', reach: { people: [], domains: [], systems: [] } }],
      keys: [
        {
          keyId: key.key_id,
          publicKey: key.public_key,
          scopes: ['test', 'strict'],
          store: 'hardware-key',
        },
      ],
      issuedAt: new Date('2026-11-28T10:00:00Z'),
      expiresAt: new Date('2027-11-28T10:00:00Z'),
    })
    const next = Buffer.from(JSON.stringify(policy))
    const signer = await base.presence(
      { keyid: key.key_id, publicKey: key.public_key },
      { root: p.root, id: first.value.project },
    )
    const envelope = await signEnvelopeWith(policyType, next, [signer])
    writeFileSync(file, next)
    writeFileSync(
      join(p.root, '.baori/trust/trust-policy.sigstore.json'),
      dsseBundleOf(envelope, signer.keyid),
    )
    assert.equal(
      await deployCommand(deployFlagsOf(argsOf(p)), p.io, { ...base, fetch: runtime(saw, 201) }),
      0,
    )
    assert.equal(saw.puts.length, 1)
    assert.match(printed(p), /already holds a trust policy, so only the runtime was updated/u)
  } finally {
    p.drop()
  }
})

// @obligation EF-05
void test('EF-05: deploy needs --to before anything is installed, and a Go refusal sends no policy', async () => {
  const p = project()
  try {
    const saw = seen()
    const base = { ...fakePresence(saw), runDeploy: goRuns(saw), fetch: runtime(saw, 201) }
    const noTo = argsOf(p)
    noTo.splice(noTo.indexOf('--to'), 2)
    await assert.rejects(deployCommand(deployFlagsOf(noTo), p.io, base), /needs --to/u)
    assert.equal(saw.go.length, 0)
    const refused = {
      ...base,
      runDeploy: goRuns(
        saw,
        '{"ok":false,"step":"check the runtime pin","code":"deploy-pin-mismatch","message":"no","recover":"Update."}',
      ),
    }
    await assert.rejects(
      deployCommand(deployFlagsOf(argsOf(p)), p.io, refused),
      /deploy-pin-mismatch/u,
    )
    assert.equal(saw.puts.length, 0)
  } finally {
    p.drop()
  }
})
