import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { inputOf, verdictOf, type Kit } from '../src/pinning/conformance.js'

type Json = Record<string, unknown>
const root = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(root, path), 'utf8')
const readJson = (path: string): Json => JSON.parse(read(path)) as Json
const CASES = [
  'valid',
  'valid-for-a-location',
  'wrong-key',
  'wrong-signature',
  'changed-bytes',
  'wrong-payload-type',
  'jws',
  'document-shape',
  'location-shape',
  'off-list-action',
  'outside-window',
  'lifetime-too-long',
  'older-document',
  'replay',
]
const payloadOf = (input: string): Json | undefined => {
  const text = Buffer.from((JSON.parse(input) as { payload: string }).payload, 'base64').toString()
  try {
    return JSON.parse(text) as Json
  } catch {
    return undefined
  }
}
const decoded = (kit: Kit): Json[] =>
  kit.cases.flatMap((one) => {
    const payload = one.input === undefined ? undefined : payloadOf(one.input)
    return payload?.trust_policy === undefined ? [] : [payload]
  })
const verdicts = async (kit: Kit): Promise<string[]> =>
  Promise.all(kit.cases.map(async (one) => JSON.stringify(await verdictOf(kit, inputOf(one)))))

// @obligation AC-3
void test('AC-3: the desired state schema is at 1.0.0 with its sha256 recorded and its id unchanged', () => {
  const text = read('schema/protocol/desired-state.json')
  const schema = JSON.parse(text) as Json
  assert.equal(schema['x-baori-contract-version'], '1.0.0')
  assert.equal(schema.$id, 'https://baori.ai/schema/protocol/desired-state.json')
  const row = (readJson('schema-versions.json') as Record<string, Json>)[
    'protocol/desired-state.json'
  ]
  assert.deepEqual(row, {
    version: '1.0.0',
    sha256: createHash('sha256').update(text).digest('hex'),
    mark: 'published',
  })
})

// @obligation AC-4
void test('AC-4: the conformance sample holds the policy digest and sequence only', () => {
  const sample = readJson('conformance/samples/desired-state.json')
  const policy = sample.trust_policy as Json
  assert.deepEqual(Object.keys(policy).sort(), ['digest', 'sequence'])
})

// @obligation AC-5
void test('AC-5: the kit generator rewrites the same fourteen cases, each carrying the policy digest and sequence', async () => {
  const out = join(mkdtempSync(join(tmpdir(), 'c9-kit-')), 'kit.json')
  const run = (): Kit => {
    execFileSync(process.execPath, ['--import', 'tsx', 'scripts/make-c9-kit.ts', out], {
      cwd: root,
      env: { ...process.env, NODE_OPTIONS: '' },
    })
    return JSON.parse(readFileSync(out, 'utf8')) as Kit
  }
  const first = run()
  const second = run()
  const committed = readJson('conformance/kit.json') as unknown as Kit
  for (const kit of [first, second, committed]) {
    assert.deepEqual(
      kit.cases.map((one) => one.name),
      CASES,
    )
    for (const payload of decoded(kit)) {
      const policy = payload.trust_policy as Json
      assert.deepEqual(Object.keys(policy).sort(), ['digest', 'sequence'])
    }
  }
  assert.deepEqual(await verdicts(first), await verdicts(second))
  assert.deepEqual(await verdicts(first), await verdicts(committed))
})

// @obligation AC-6
void test('AC-6: every case of the regenerated kit gives its verdict in TypeScript', async () => {
  const kit = readJson('conformance/kit.json') as unknown as Kit
  for (const one of kit.cases) {
    const got = await verdictOf(kit, inputOf(one))
    assert.equal(got.verdict, one.verdict, one.name)
    if (got.verdict === 'refuse') assert.equal(got.code, one.code, one.name)
  }
  assert.equal(kit.cases.filter((one) => one.verdict === 'accept').length, 2)
})

const filesUnder = (dir: string): string[] =>
  readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    if (['node_modules', 'dist', '.git', '.paqad'].includes(name)) return []
    const info = statSync(path)
    if (info.isDirectory()) return filesUnder(path)
    return info.isFile() && info.size < 5_000_000 ? [path] : []
  })

// @obligation AC-7
void test('AC-7: the kit pins one public test key and no private key block is committed with it', () => {
  const kit = readJson('conformance/kit.json') as unknown as Kit
  assert.deepEqual(
    kit.keys.map((key) => key.keyid),
    ['egret-document-1'],
  )
  assert.match(kit.keys[0]?.public_key ?? '', /^-----BEGIN PUBLIC KEY-----/u)
  const marker = new RegExp(
    `BEGIN (${['', 'EC ', 'RSA ', 'ENCRYPTED '].join('|')})PRIVATE KEY`,
    'u',
  )
  const repo = join(root, '..', '..')
  const walked = [root, join(repo, 'runtime'), join(repo, '.github/workflows')].flatMap(filesUnder)
  for (const path of walked) {
    assert.equal(marker.test(readFileSync(path, 'utf8')), false, path)
  }
})
