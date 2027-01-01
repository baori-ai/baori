import assert from 'node:assert/strict'
import { createHash, generateKeyPairSync, sign } from 'node:crypto'
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { arch } from 'node:process'
import { test, type TestContext } from 'node:test'
import { setImmediate } from 'node:timers/promises'

import { helperWaitMs, keyIdOf, type Laptop } from '@baori/signer'

import { firstPolicyOf } from '../src/cli/deploy/first-policy.js'
import { doctorRun } from '../src/cli/doctor/doctor-run.js'
import { presenceLines, releasedHelpers } from '../src/cli/doctor/doctor-presence.js'
import { presenceFlagsOf } from '../src/cli/key/presence-command.js'
import { main } from '../src/cli/main.js'
import { keep, type Kept } from './cli-support.js'

const usual = '.baori/trust/presence-key.pem'

const newKey = () => {
  const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
  const spki = pair.publicKey.export({ type: 'spki', format: 'der' })
  return { ...pair, id: keyIdOf(spki), spki: spki.toString('base64') }
}
type Key = ReturnType<typeof newKey>

/** A computer with an installed helper, a project folder, and what the commands printed. */
interface Desk {
  readonly root: string
  readonly helper: string
  readonly laptop: Laptop
  readonly io: Kept
  readonly key: Key
}

const says = (value: unknown): string =>
  `process.stdout.write(${JSON.stringify(`${JSON.stringify(value)}\n`)})`

const holds = (key: Key, store = 'hardware-key'): string =>
  says({
    ok: true,
    key_id: key.id,
    scheme: 'ecdsa-p256-sha256',
    public_key_base64: key.spki,
    store,
  })

function desk(t: TestContext, body: (key: Key) => string, platform = process.platform): Desk {
  const base = mkdtempSync(join(tmpdir(), 'presence-'))
  t.after(() => {
    rmSync(base, { recursive: true, force: true })
  })
  const root = join(base, 'project')
  const helper = join(base, 'baori-presence-helper')
  const key = newKey()
  mkdirSync(root)
  const laptop: Laptop = {
    home: base,
    env: () => undefined,
    platform,
    ...(process.getuid === undefined ? {} : { programsOwner: process.getuid() }),
  }
  const at = { root, helper, laptop, io: keep(root), key }
  answers(at, body(key))
  return at
}

function answers(at: Desk, body: string): void {
  writeFileSync(
    at.helper,
    `#!${process.execPath}\nprocess.stdin.resume()\nprocess.stdin.on('end', () => { ${body} })\n`,
  )
  chmodSync(at.helper, 0o755)
}

const enrol = (at: Desk, ...args: string[]): Promise<number> =>
  main(['key:presence', ...args], at.io, {
    buildGuard: () => Promise.reject(new Error('no guard is needed')),
    presenceHome: { laptop: at.laptop, installed: at.helper },
  })

// @obligation AC-113
void test('AC-113: an enrolled key is written once, given again as it is, and never written over', async (t) => {
  const at = desk(t, holds)
  assert.equal(await enrol(at), 0, at.io.errors.join('\n'))
  const file = join(at.root, usual)
  const text = readFileSync(file, 'utf8')
  assert.match(text, /^-----BEGIN PUBLIC KEY-----/u)
  assert.deepEqual(readdirSync(at.root, { recursive: true }).toSorted(), [
    '.baori',
    '.baori/trust',
    usual,
  ])
  const said = at.io.lines.join('\n')
  assert.match(said, new RegExp(`Key id: ${at.key.id}`, 'u'))
  assert.match(said, /Key store: a hardware key, as the presence helper says\. Baori cannot check/u)
  assert.match(
    said,
    /Next: baori deploy --target server --to \S+ .*--presence-key \.baori\/trust\/presence-key\.pem/u,
  )
  assert.equal(await enrol(at), 0)
  assert.match(at.io.lines.join('\n'), /already holds this key/u)
  const other = newKey()
  answers(at, holds(other, 'secure-enclave'))
  assert.equal(await enrol(at), 1)
  assert.match(at.io.errors.join('\n'), /was not changed\. Run baori key:presence --out/u)
  assert.equal(readFileSync(file, 'utf8'), text)
  assert.equal(await enrol(at, '--out', 'mine.pem'), 0)
  assert.match(at.io.lines.join('\n'), /the Secure Enclave of this Mac/u)
  writeFileSync(join(at.root, 'notes.txt'), 'not a key')
  assert.equal(await enrol(at, '--out', 'notes.txt'), 1)
  assert.equal(readFileSync(join(at.root, 'notes.txt'), 'utf8'), 'not a key')
})

// @obligation AC-113
void test('AC-113: with no key, a cancel or a device that fails nothing is written and the next step is named', async (t) => {
  const refused = (code: string) => says({ ok: false, code, sentence: 'The helper says so.' })
  const cases: readonly (readonly [string, NodeJS.Platform, RegExp])[] = [
    ['no-key', 'darwin', /holds no key yet.*baori-presence-helper" create, then run baori key:/u],
    ['no-key', 'linux', /P-256 key in the signature slot.*then run baori key:presence again/u],
    ['cancelled', 'linux', /You cancelled.*nothing was written\. Run baori key:presence again/u],
    ['device-failed', 'linux', /unlock it or connect it again/u],
  ]
  for (const [code, platform, sentence] of cases) {
    const at = desk(t, () => refused(code), platform)
    assert.equal(await enrol(at), 1)
    assert.match(at.io.errors.join('\n'), sentence)
    assert.deepEqual(readdirSync(at.root), [])
  }
})

// @obligation AC-113
void test('AC-113: after 60 seconds without an answer nothing is written and the command to run again is named', async (t) => {
  const at = desk(t, () => 'setInterval(() => undefined, 1000)')
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const seen = { ended: false }
  const asked = enrol(at).finally(() => {
    seen.ended = true
  })
  while (!seen.ended) {
    t.mock.timers.tick(helperWaitMs)
    await setImmediate()
  }
  assert.equal(await asked, 1)
  assert.match(at.io.errors.join('\n'), /60 seconds.*nothing was written\. Run baori key:presence/u)
  assert.equal(existsSync(join(at.root, usual)), false)
})

void test('AC-113: an unknown flag, a name and an empty --out are refused before the helper is asked', () => {
  assert.equal(presenceFlagsOf([]), usual)
  assert.equal(presenceFlagsOf(['--out', 'a.pem']), 'a.pem')
  for (const args of [['--key', 'x'], ['mine'], ['--out'], ['--out', '']])
    assert.throws(() => presenceFlagsOf(args), { code: 'bad-flag' }, args.join(' '))
})

// @obligation AC-116
void test('AC-116: the key of a software test helper is not enrolled, and no policy is made with it', async (t) => {
  const at = desk(t, (key) => holds(key, 'software'))
  assert.equal(await enrol(at), 1)
  const testBuild = /test build with a software key, and a real presence key is needed/u
  assert.match(at.io.errors.join('\n'), testBuild)
  assert.deepEqual(readdirSync(at.root), [])
  const file = join(at.root, 'presence.pem')
  writeFileSync(file, at.key.publicKey.export({ type: 'spki', format: 'pem' }))
  const flags = { target: 'server', environment: 'production', presenceKey: file } as never
  const signs = (store: 'software' | 'hardware-key') => ({
    store: store as 'hardware-key',
    keyid: at.key.id,
    scheme: 'ecdsa-p256-sha256' as const,
    presence: true,
    sign: (pae: Uint8Array) =>
      Promise.resolve(new Uint8Array(sign('sha256', pae, at.key.privateKey))),
  })
  const policyWith = (store: 'software' | 'hardware-key') =>
    firstPolicyOf(flags, at.io, { presence: () => Promise.resolve(signs(store)) })
  await assert.rejects(policyWith('software'), /real presence key/u)
  assert.equal(existsSync(join(at.root, '.baori/trust/trust-policy.json')), false)
  await policyWith('hardware-key')
  const kept = JSON.parse(
    readFileSync(join(at.root, '.baori/trust/trust-policy.json'), 'utf8'),
  ) as {
    keys: { store: string }[]
  }
  assert.equal(kept.keys[0]?.store, 'hardware-key')
})

void test('AC-114: doctor prints the installed helper beside the released one, and nothing when there is none', async (t) => {
  const at = desk(t, holds, 'darwin')
  const digest = createHash('sha256').update(readFileSync(at.helper)).digest('hex')
  const check = { laptop: at.laptop, installed: at.helper }
  const line = (released: Record<string, string>) =>
    presenceLines({ ...check, released }).join('\n')
  assert.match(line({ [`darwin-${arch}`]: digest }), /the released one is the same\. Apple's own/u)
  assert.match(line({ [`darwin-${arch}`]: 'other' }), /is other, so install the released helper/u)
  assert.match(line({}), new RegExp(`sha256 ${digest}; this version of baori records no`, 'u'))
  assert.deepEqual(presenceLines({ ...check, installed: join(at.root, 'none') }), [])
  assert.deepEqual(presenceLines({ laptop: { ...at.laptop, platform: 'aix' } }), [])
  assert.equal(typeof releasedHelpers(), 'object')
  mkdirSync(join(at.root, '.baori', 'plans'), { recursive: true })
  writeFileSync(join(at.root, '.baori', 'connections.json'), '{"format":1,"connections":{}}')
  await doctorRun(['--fakes'], at.io, { presence: check, probe: () => true })
  assert.match(at.io.lines.join('\n'), new RegExp(`Presence helper: sha256 ${digest}`, 'u'))
})
