import assert from 'node:assert/strict'
import { mkdir, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildPolicy, policyStrictKey } from '../src/index.ts'
import {
  fakeHelper,
  fakeKey,
  helperRan,
  laptopAt,
  projectIn,
  refusedWith,
  tempFolder,
  type FakeKey,
} from './signer-support.ts'

const projectName = 'P-01M89HTRXP29V1Q0SWGP814FR5'

async function withPolicy(text: string | ((keys: FakeKey[]) => string), keys: FakeKey[]) {
  const base = await tempFolder()
  const project = await projectIn(base)
  await mkdir(join(project.root, '.baori', 'trust'), { recursive: true })
  const body = typeof text === 'string' ? text : text(keys)
  await writeFile(join(project.root, '.baori', 'trust', 'trust-policy.json'), body)
  return { base, project, laptop: laptopAt(base) }
}

const policyOf = (keys: readonly FakeKey[], scopes: readonly (readonly string[])[]): string => {
  const { policy } = buildPolicy({
    project: projectName,
    environments: [{ name: 'staging', reach: { people: [], domains: [], systems: [] } }],
    keys: keys.map((key, at) => ({
      keyId: key.keyid,
      publicKey: key.publicKey,
      scopes: scopes[at] ?? ['test'],
      store: 'hardware-key',
    })),
    issuedAt: new Date('2026-11-26T09:00:00Z'),
    expiresAt: new Date('2027-06-26T09:00:00Z'),
  })
  return JSON.stringify(policy)
}

const holding = (key: FakeKey): string =>
  `out(request.key_id === ${JSON.stringify(key.keyid)} ? { ok: true, key_id: request.key_id, scheme: 'ecdsa-p256-sha256', public_key_base64: ${JSON.stringify(key.publicKey)} } : { ok: false, code: 'no-key', sentence: 'No such key.' })`

// @obligation UE-09
void test('UE-09: the one strict presence key of the policy is the strict key, with no helper run', async () => {
  const mine = fakeKey()
  const at = await withPolicy(
    (keys) => policyOf(keys, [['test'], ['test', 'strict']]),
    [fakeKey(), mine],
  )
  const helper = await fakeHelper(at.base, mine, holding(mine))
  try {
    const key = await policyStrictKey(at.laptop, helper)(at.project)
    assert.deepEqual(key, { keyid: mine.keyid, publicKey: mine.publicKey })
    assert.equal(await helperRan(helper), false)
  } finally {
    await rm(at.base, { recursive: true, force: true })
  }
})

// @obligation UE-09
void test('UE-09: with several strict keys the one the helper holds is the strict key; none held is refused', async () => {
  const mine = fakeKey()
  const keys = [fakeKey(), mine]
  const at = await withPolicy((all) => policyOf(all, [['strict'], ['strict']]), keys)
  try {
    const helper = await fakeHelper(at.base, mine, holding(mine))
    assert.equal((await policyStrictKey(at.laptop, helper)(at.project)).keyid, mine.keyid)
    const other = fakeKey()
    const stranger = await fakeHelper(at.base, other, {
      name: 'other.cjs',
      body: holding(other),
    })
    await assert.rejects(
      policyStrictKey(at.laptop, stranger)(at.project),
      refusedWith('release-input-broken'),
    )
    const odd = await fakeHelper(at.base, other, {
      name: 'odd.cjs',
      body: "out({ ok: true, key_id: request.key_id, scheme: 'ecdsa-p256-sha256', signature_base64: 'c2lnbg==' })",
    })
    await assert.rejects(
      policyStrictKey(at.laptop, odd)(at.project),
      refusedWith('signer-helper-reply'),
    )
  } finally {
    await rm(at.base, { recursive: true, force: true })
  }
})

// @obligation UE-09
void test('UE-09: a policy with no strict key, no policy, or a broken one is refused', async () => {
  const none = await withPolicy((keys) => policyOf(keys, [['test']]), [fakeKey()])
  await assert.rejects(
    policyStrictKey(none.laptop)(none.project),
    refusedWith('release-input-broken'),
  )
  const base = await tempFolder()
  await assert.rejects(
    policyStrictKey(laptopAt(base))(await projectIn(base)),
    refusedWith('release-no-trust-policy'),
  )
  for (const text of ['{not json', '{"keys":[]}']) {
    const broken = await withPolicy(text, [])
    await assert.rejects(
      policyStrictKey(broken.laptop)(broken.project),
      refusedWith('release-input-broken'),
    )
  }
})
