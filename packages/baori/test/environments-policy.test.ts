import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { TrustPolicy } from '@baori/contract'

import type { DeployFlags } from '../src/cli/deploy/deploy-flags.js'
import { firstPolicyOf } from '../src/cli/deploy/first-policy.js'
import { environmentsPath } from '../src/environments/load.js'
import { fakePresence, project, seen, type Project } from './ship/first-policy-support.js'

// @obligation AC-138

const environments = {
  staging: {
    rules: 'test',
    limits: { max_runs_per_day: 200 },
    reach: { domains: ['example.com'], systems: ['shop'] },
  },
  try: { rules: 'test', limits: { max_runs_per_day: 25 } },
  production: { rules: 'production' },
}

function withFile(p: Project, listed: unknown = environments): void {
  mkdirSync(join(p.root, '.baori/config'), { recursive: true })
  const file = {
    schema_version: '1.0.0',
    doc_type: 'baori.environments',
    environments: listed,
    routes: [{ branch: 'main', to: 'staging' }],
  }
  writeFileSync(join(p.root, environmentsPath), JSON.stringify(file))
}

const json = (path: string): unknown => JSON.parse(readFileSync(path, 'utf8')) as unknown

/** Makes the first policy for an environment and gives the policy inside the signature, not only the file beside it. */
async function signedFor(p: Project, environment: string): Promise<TrustPolicy> {
  const flags: DeployFlags = {
    target: 'server',
    environment,
    estimate: false,
    presenceKey: p.keyFile,
  }
  const saw = seen()
  await firstPolicyOf(flags, p.io, fakePresence(saw))
  assert.equal(saw.signs.count, 1)
  const trust = join(p.root, '.baori/trust')
  const bundle = json(join(trust, 'trust-policy.sigstore.json')) as {
    dsseEnvelope: { payload: string }
  }
  const signed = JSON.parse(
    Buffer.from(bundle.dsseEnvelope.payload, 'base64').toString('utf8'),
  ) as TrustPolicy
  assert.deepEqual(signed, json(join(trust, 'trust-policy.json')))
  return signed
}

void test('AC-138: the limits in the environments file are in the signed first policy', async () => {
  const p = project()
  try {
    withFile(p)
    const { environments: held } = await signedFor(p, 'staging')
    assert.equal(held.staging?.max_runs_per_day, 200)
    assert.equal(held.try?.max_runs_per_day, 25)
    assert.deepEqual(held.staging.reach.domains, ['example.com'])
    assert.deepEqual(held.staging.reach.systems, [{ host: 'shop', data: 'test' }])
  } finally {
    p.drop()
  }
})

void test('AC-138: an environment the file does not list is still made, beside those of the file', async () => {
  const p = project()
  try {
    withFile(p)
    const { environments: held } = await signedFor(p, 'preview')
    assert.deepEqual(held.preview?.reach.domains, [])
    assert.deepEqual(held.preview.reach.systems, [])
    assert.equal(held.staging?.max_runs_per_day, 200)
  } finally {
    p.drop()
  }
})

void test('AC-138: with no environments file the first policy holds the deployed environment alone', async () => {
  const p = project()
  try {
    assert.deepEqual(Object.keys((await signedFor(p, 'staging')).environments), ['staging'])
  } finally {
    p.drop()
  }
})

void test('AC-138: a broken environments file stops the deploy before anything is signed', async () => {
  const p = project()
  try {
    withFile(p, { staging: { rules: 'loud' } })
    const saw = seen()
    const flags: DeployFlags = {
      target: 'server',
      environment: 'staging',
      estimate: false,
      presenceKey: p.keyFile,
    }
    await assert.rejects(firstPolicyOf(flags, p.io, fakePresence(saw)))
    assert.equal(saw.signs.count, 0)
  } finally {
    p.drop()
  }
})
