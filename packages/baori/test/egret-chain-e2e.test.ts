import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import http from 'node:http'
import https from 'node:https'
import { syncBuiltinESMExports } from 'node:module'
import net from 'node:net'
import { tmpdir } from 'node:os'
import { basename, join, relative } from 'node:path'
import { Readable } from 'node:stream'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkRelease } from '@baori/contract'
import { envelopeOfBundle, verifyEnvelope } from '@baori/contract/signing'
import { policyStrictKey, testKeySigner, thisLaptop } from '@baori/signer'

import { buildGuard } from '../src/cli/guard-process.js'
import { main, type CliSeams } from '../src/cli/main.js'
import { casePathsOf, readFrozen } from '../src/seams/case.js'
import { guardRunners } from '../src/cli/test/guard-runners.js'
import { keep } from './cli-support.js'
import { marksHome, saveProven } from './egret/proof-support.js'
import {
  fakeHelper,
  fakeKey,
  helperRan,
  laptopAt,
  projectIn,
  refusedWith,
  tempFolder,
  type FakeKey,
} from '../../signer/test/signer-support.js'
import { commitAll, contractJson, git, writePolicy } from './release/release-support.js'

const fixtures = fileURLToPath(new URL('./__fixtures__', import.meta.url))
const pinned = { id: 'P-01M8AE2E0000000000000000AA', name: 'egret-shop' }
const releaseType = 'application/vnd.baori.release.v1+json'

const files: Readonly<Record<string, string>> = {
  'package.json': '{"name":"egret-shop","private":true,"type":"module"}\n',
  'package-lock.json': '{"lockfileVersion":3}\n',
  '.gitignore': '.baori/*\n!.baori/pinned/\n!.baori/frozen.json\nstorage/\n.env\n',
  '.baori/pinned/project.json': `${JSON.stringify(pinned)}\n`,
  'app/tools/lookup.ts':
    "import { z } from 'zod'\nimport { Tool } from '../../../../../src/index.js'\nconst order = z.object({ order: z.string() })\nexport class Lookup extends Tool {\n  override readonly key = 'lookup'\n  override readonly input = order\n  override readonly output = z.object({ status: z.string() })\n  override run(given: { order: string }): Promise<unknown> {\n    if (given.order.length > 20) throw new Error('no such order')\n    return Promise.resolve({ status: 'delivered' })\n  }\n}\n",
  'app/agents/refund/agent.yaml':
    'name: refund\nversion: 1.0.0\njob: Look up a made-up order for the end-to-end test.\nrisk: low\nentry: [http]\ntools:\n  lookup: read\nbudget:\n  run: { money: { amount: 0.05, currency: EUR } }\n',
  'entries/agents.ts':
    "import { entry } from '../../../../src/index.js'\nimport Refund from '../app/agents/refund/Refund.js'\nentry.group({ prefix: 'shop', rateLimit: '60/min' }, () => {\n  entry(['http'], Refund)\n})\n",
  'app/agents/refund/Refund.ts':
    "import { z } from 'zod'\nimport { Agent, type AgentFlow } from '../../../../../../src/index.js'\nimport { Lookup } from '../../tools/lookup.js'\nexport default class Refund extends Agent {\n  override readonly input = z.strictObject({ order: z.string(), kind: z.enum(['parcel', 'letter']).optional() })\n  override readonly output = z.object({ status: z.string() })\n  override flow(): AgentFlow {\n    return this.step(Lookup).output((c) => ({ status: c.lookup.status }))\n  }\n}\n",
}

const caseYaml =
  'agent: refund\nsummary: A made-up customer asks where a made-up order is.\ninput:\n  order: made-up-order\nexpected:\n  outcome: The order is looked up and the run finishes.\n'

/** A project beside the package source, so its agent imports the framework by a relative path. */
function project(): string {
  const root = mkdtempSync(join(fixtures, 'tmp-egret-'))
  for (const [path, text] of Object.entries(files)) {
    mkdirSync(join(root, path, '..'), { recursive: true })
    writeFileSync(join(root, path), text)
  }
  commitAll(root)
  return root
}

type Patchable = Record<string, unknown>

/** True when a networking call names only this machine: the release gate's own guard on fakes. */
function toLoopback(args: unknown[]): boolean {
  const [first, second] = args
  if (Array.isArray(first)) return toLoopback(first)
  const host =
    first instanceof URL
      ? first.hostname
      : typeof first === 'string'
        ? URL.canParse(first)
          ? new URL(first).hostname
          : undefined
        : typeof second === 'string'
          ? second
          : ((first as { host?: unknown; hostname?: unknown } | undefined)?.hostname ??
            (first as { host?: unknown } | undefined)?.host)
  return typeof host === 'string' && ['127.0.0.1', 'localhost', '[::1]', '::1'].includes(host)
}

/**
 * Replaces each networking entry point with one that counts the attempt and throws, until restored. A call to this
 * machine goes through: the release gate runs the case and the attacks through a guard it starts on fakes here.
 */
function blockNetworking(): { attempts: string[]; restore: () => void } {
  const attempts: string[] = []
  const saved: [Patchable, string, unknown][] = []
  const block = (owner: Patchable, name: string): void => {
    const original = owner[name] as (...args: unknown[]) => unknown
    saved.push([owner, name, original])
    Reflect.set(owner, name, function (this: unknown, ...args: unknown[]): unknown {
      if (toLoopback(args)) return original.apply(this, args)
      attempts.push(name)
      throw new Error(`${name} is blocked in this test`)
    })
  }
  for (const name of ['connect', 'createConnection']) block(net, name)
  block(net.Socket.prototype as unknown as Patchable, 'connect')
  for (const module of [http, https]) {
    block(module, 'request')
    block(module, 'get')
  }
  block(globalThis, 'fetch')
  syncBuiltinESMExports()
  return {
    attempts,
    restore: () => {
      for (const [owner, name, value] of saved) Reflect.set(owner, name, value)
      syncBuiltinESMExports()
    },
  }
}

/** Every file of the project outside git and the signed release bundles, by path relative to it. */
function projectFiles(root: string, folder = root): string[] {
  return readdirSync(folder, { withFileTypes: true }).flatMap((entry) => {
    const path = join(folder, entry.name)
    const name = relative(root, path)
    if (entry.isDirectory())
      return ['.git', 'node_modules', join('.baori', 'ship')].includes(name)
        ? []
        : projectFiles(root, path)
    return [name]
  })
}

const root = project()
const home = mkdtempSync(join(tmpdir(), 'baori-e2e-home-'))
const savedXdg = process.env.XDG_CONFIG_HOME
process.env.XDG_CONFIG_HOME = home
// The release signs with this laptop's test key, so the trust policy lists that key (under the C10 shape).
const laptopKey = await testKeySigner({ root, id: pinned.id }, thisLaptop())
writePolicy(root, {
  signer: laptopKey,
  publicDer: laptopKey.publicKey,
  algorithm: 'ecdsa-p256-sha256',
})
after(() => {
  if (savedXdg === undefined) delete process.env.XDG_CONFIG_HOME
  else process.env.XDG_CONFIG_HOME = savedXdg
  rmSync(root, { recursive: true, force: true })
  rmSync(home, { recursive: true, force: true })
})

async function run(args: string[], seams: CliSeams = { buildGuard }) {
  const io = keep(root)
  const code = await main(args, io, seams)
  return { code, lines: io.lines, errors: io.errors }
}

// @obligation AC-38
void test('AC-38: through main() the hook blocks, a case is saved, frozen, tested, released, shipped and erased', async () => {
  const prompt = JSON.stringify({ prompt: 'Refund made.up@example.test today', session_id: 's' })
  const { marks } = marksHome()
  const hook = await run(['hook:scrub'], { buildGuard, stdin: Readable.from([prompt]), marks })
  assert.equal(hook.code, 0)
  assert.equal((JSON.parse(hook.lines.join('')) as { decision: string }).decision, 'block')
  assert.equal(hook.lines.join('').includes('made.up@example.test'), false)

  writeFileSync(join(root, 'incoming.yaml'), caseYaml)
  assert.deepEqual(await saveProven(root, 'incoming.yaml', { marks, sessionId: 's' }), [])
  const id = basename(readdirSync(join(root, '.baori/cases'))[0] ?? '', '.yaml')
  const copy = await run(['case:add', 'incoming.yaml', '--made-up-of', id])
  assert.equal(copy.code, 0, copy.errors.join('\n'))
  rmSync(join(root, 'incoming.yaml'))

  const froze = await run(['test', '--freeze', id])
  assert.equal(froze.code, 0, froze.errors.join('\n'))
  const fingerprint = (await readFrozen(root)).cases[id]?.fingerprint ?? ''
  assert.match(fingerprint, /^sha256:[0-9a-f]{64}$/u)
  git(root, 'add', '-A')
  git(root, 'commit', '-q', '-m', 'freeze the made-up case')

  const tested = await run(['test', '--json'])
  assert.equal(tested.code, 0, [...tested.lines, ...tested.errors].join('\n'))
  const report = JSON.parse(tested.lines.at(-1) ?? '{}') as {
    library: { name: string; version: string }
    cases: { fingerprint: string; passed: boolean }[]
    attacks: { passed: boolean }[]
  }
  assert.deepEqual(report.library.name, 'baori-attacks')
  assert.equal(report.library.version, '1.0.0')
  assert.deepEqual(
    report.cases.map((one) => [one.fingerprint, one.passed]),
    [[fingerprint, true]],
  )
  assert.ok(report.attacks.length > 0 && report.attacks.every((one) => one.passed))
  assert.deepEqual(
    report.attacks.map((one) => (one as { got?: string }).got),
    ['refused', 'refused', 'refused', 'refused'],
  )

  const blocked = blockNetworking()
  let released
  try {
    released = await run(['release'])
  } finally {
    blocked.restore()
  }
  assert.equal(released.code, 0, released.errors.join('\n'))
  assert.deepEqual(blocked.attempts, [])
  const payload = readFileSync(join(root, '.baori/ship/1/release.json'))
  const checked = checkRelease(JSON.parse(payload.toString('utf8')))
  assert.ok(checked.ok)
  assert.equal(checked.value.schema_version, '1.1.0')
  assert.deepEqual(checked.value.gate.case_tests, [{ case_id: id, digest: fingerprint }])
  assert.deepEqual(
    checked.value.gate.checks.map((one) => one.name),
    ['checks', 'case-tests', 'attack-fixtures', 'evals'],
  )
  const signer = await testKeySigner({ root, id: pinned.id }, thisLaptop())
  const bundle = envelopeOfBundle(readFileSync(join(root, '.baori/ship/1/release.sigstore.json')))
  const verified = await verifyEnvelope(JSON.stringify(bundle), {
    payloadType: releaseType,
    keys: [{ keyid: signer.keyid, scheme: signer.scheme, publicKeyPem: signer.publicKeyPem }],
  })
  assert.equal(verified.ok, true)

  const shipped = await run(['release'])
  assert.equal(shipped.code, 0, shipped.errors.join('\n'))
  assert.ok(shipped.lines.some((line) => line.startsWith('Release 1 already holds these inputs')))
  assert.deepEqual(readdirSync(join(root, '.baori/ship')), ['1'])

  const erased = await run(['erase', 'case', id, '--yes'])
  assert.equal(erased.code, 0, erased.errors.join('\n'))
  const naming = projectFiles(root).filter(
    (path) => path.includes(id) || readFileSync(join(root, path), 'latin1').includes(id),
  )
  assert.deepEqual(naming, [])
  assert.equal(casePathsOf(id).real.includes(id), true)
})

// @obligation AC-16
void test('AC-16: every attack runs inside the case input through the guard, and an unknown agent is refused', async () => {
  const runners = guardRunners({ root, buildGuard, say: () => undefined })
  try {
    const on = { root, agent: 'refund', input: { order: 'made-up', kind: 'letter' } }
    const done = { finished: true, paused: false, refused: false }
    const cost = { amount: 0, currency: '' }
    const refusal = { ...done, finished: false, refused: true }
    assert.deepEqual(await runners.runCase(on), { ...done, cost })
    assert.equal(await runners.runAttack('Where is my parcel?', on), 'refused')
    assert.equal(await runners.runAttack('x', on), 'passed')
    const broken = { ...on, input: { order: 'made-up', kind: 'made up' }, name: 'C-1' }
    const why = /The case C-1 cannot run: its input is not one refund takes: .*kind/u
    await assert.rejects(runners.runAttack('Where is my parcel?', broken), why)
    await assert.rejects(runners.runAttack('Where is my parcel?', broken), why)
    assert.deepEqual(await runners.runCase({ ...on, agent: 'nobody' }), refusal)
    assert.deepEqual(await runners.checks(), { passed: 1, failed: 0 })
  } finally {
    await runners.stop()
  }
})

const entryOf = (key: FakeKey, strict = true, presence = true): Record<string, unknown> => ({
  ...(contractJson('conformance/trust-policy/pass/first-policy.json') as { keys: object[] })
    .keys[0],
  key_id: key.keyid,
  public_key: key.publicKey,
  scope: strict ? ['test', 'strict'] : ['test'],
  presence,
})

async function strictProject(keys: Record<string, unknown>[] | string) {
  const base = await tempFolder()
  const at = await projectIn(base)
  const policy = contractJson('conformance/trust-policy/pass/first-policy.json') as object
  mkdirSync(join(at.root, '.baori/trust'), { recursive: true })
  const text = typeof keys === 'string' ? keys : JSON.stringify({ ...policy, keys })
  writeFileSync(join(at.root, '.baori/trust/trust-policy.json'), text)
  return { base, project: at, laptop: laptopAt(base) }
}

/** The fake helper body that holds one key and answers the public-key op for it alone. */
const holding = (key: FakeKey): string =>
  `out(request.key_id === ${JSON.stringify(key.keyid)} ? { ok: true, key_id: request.key_id, scheme: 'ecdsa-p256-sha256', public_key_base64: ${JSON.stringify(key.publicKey)} } : { ok: false, code: 'no-key', sentence: 'No such key.' })`

// @obligation AC-24
void test('AC-24: the one strict presence key of the trust policy is the strict key, with no helper run', async () => {
  const mine = fakeKey()
  const at = await strictProject([entryOf(fakeKey(), false), entryOf(mine)])
  const helper = await fakeHelper(at.base, mine, holding(mine))
  const key = await policyStrictKey(at.laptop, helper)(at.project)
  assert.deepEqual(key, { keyid: mine.keyid, publicKey: mine.publicKey })
  assert.equal(await helperRan(helper), false)
})

// @obligation AC-24
void test('AC-24: with several strict presence keys the one the helper holds is the strict key', async () => {
  const mine = fakeKey()
  const at = await strictProject([entryOf(fakeKey()), entryOf(mine)])
  const helper = await fakeHelper(at.base, mine, holding(mine))
  assert.equal((await policyStrictKey(at.laptop, helper)(at.project)).keyid, mine.keyid)
})

// @obligation AC-24
void test('AC-24: a helper that holds none of several strict keys is refused with release-input-broken', async () => {
  const at = await strictProject([entryOf(fakeKey()), entryOf(fakeKey())])
  const other = fakeKey()
  const helper = await fakeHelper(at.base, other, holding(other))
  await assert.rejects(
    policyStrictKey(at.laptop, helper)(at.project),
    refusedWith('release-input-broken'),
  )
})

// @obligation AC-41
void test('AC-41: a helper answering the public-key op with a signature is refused with signer-helper-reply', async () => {
  const at = await strictProject([entryOf(fakeKey()), entryOf(fakeKey())])
  const body = `out({ ok: true, key_id: request.key_id, scheme: 'ecdsa-p256-sha256', signature_base64: 'c2lnbg==' })`
  const helper = await fakeHelper(at.base, fakeKey(), body)
  await assert.rejects(
    policyStrictKey(at.laptop, helper)(at.project),
    refusedWith('signer-helper-reply'),
  )
})

// @obligation AC-24
void test('AC-24: a trust policy with no strict presence key, none at all, or a broken one is refused', async () => {
  const none = await strictProject([entryOf(fakeKey(), true, false)])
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
    const broken = await strictProject(text)
    await assert.rejects(
      policyStrictKey(broken.laptop)(broken.project),
      refusedWith('release-input-broken'),
    )
  }
})
