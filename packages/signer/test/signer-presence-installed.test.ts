import assert from 'node:assert/strict'
import { chmod, mkdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  buildPolicy,
  helperVariable,
  installedKey,
  policyStrictKey,
  presenceSigner,
  presenceStore,
  resolveHelper,
  type Laptop,
  type ProjectRef,
} from '../src/index.ts'
import {
  fakeHelper,
  fakeKey,
  goodBody,
  helperRan,
  laptopAt,
  projectIn,
  refusedWith,
  releasePae,
  tempFolder,
  type FakeKey,
} from './signer-support.ts'

const gives = (key: FakeKey, store: string | undefined, scheme = 'ecdsa-p256-sha256'): string =>
  `out(${JSON.stringify({ ok: true, key_id: key.keyid, scheme, public_key_base64: key.publicKey, store })})`

interface Bench {
  readonly base: string
  readonly folder: string
  readonly project: ProjectRef
  readonly key: FakeKey
  readonly laptop: Laptop
}

/** A computer with a folder of its own for the installed helper. */
async function bench(key = fakeKey()): Promise<Bench> {
  const base = await tempFolder()
  const folder = join(base, 'Baori')
  await mkdir(folder, { mode: 0o755 })
  return { base, folder, key, project: await projectIn(base), laptop: laptopAt(base) }
}

const placeOf = (at: Bench, installed: string) => ({
  project: at.project,
  laptop: at.laptop,
  installed,
})

// @obligation AC-114
void test('AC-114: an installed helper another user owns, or others can change, is refused before it starts', async (t) => {
  const cases: Readonly<Record<string, (at: Bench, helper: string) => Promise<Laptop>>> = {
    'another user owns it': (at) =>
      Promise.resolve({ ...at.laptop, programsOwner: (process.getuid?.() ?? 0) + 1 }),
    'others can write it': async (at, helper) => {
      await chmod(helper, 0o757)
      return at.laptop
    },
    'its folder can be written by others': async (at) => {
      await chmod(at.folder, 0o777)
      return at.laptop
    },
    'its folder is shared, even with a sticky bit': async (at) => {
      await chmod(at.folder, 0o1777)
      return at.laptop
    },
    'a folder above can be written by a group': async (at) => {
      await chmod(at.base, 0o770)
      return at.laptop
    },
  }
  for (const [name, spoil] of Object.entries(cases))
    await t.test(name, async () => {
      const at = await bench()
      const helper = await fakeHelper(at.folder, at.key, gives(at.key, 'hardware-key'))
      const place = { ...placeOf(at, helper), laptop: await spoil(at, helper) }
      const unsafe = refusedWith('signer-helper-unsafe')
      await assert.rejects(installedKey(place), unsafe)
      await assert.rejects(presenceSigner(at.key, place), unsafe)
      assert.equal(await helperRan(helper), false)
    })
})

// @obligation AC-114
void test('AC-114: the installed helper of this computer is used, and Windows has no such owner to read', async () => {
  const at = await bench()
  const helper = await fakeHelper(at.folder, at.key, gives(at.key, 'secure-enclave'))
  await chmod(at.base, 0o1777)
  assert.equal((await installedKey(placeOf(at, helper))).store, 'secure-enclave')
  await chmod(at.folder, 0o777)
  const windows: Laptop = { ...at.laptop, platform: 'win32' }
  assert.match(await resolveHelper(at.project, windows, helper), /helper\.cjs$/u)
})

// @obligation AC-114
void test('AC-114: with BAORI_PRESENCE_HELPER set a key is not enrolled, and no helper starts', async () => {
  const at = await bench()
  const body = gives(at.key, 'hardware-key')
  const installed = await fakeHelper(at.folder, at.key, body)
  const named = await fakeHelper(at.base, at.key, { body, name: 'named.cjs' })
  const laptop = laptopAt(at.base, { [helperVariable]: named })
  await assert.rejects(
    installedKey({ ...placeOf(at, installed), laptop }),
    refusedWith('signer-helper-variable'),
  )
  assert.deepEqual([await helperRan(installed), await helperRan(named)], [false, false])
})

// @obligation AC-115
void test('AC-115: a helper with no such key and one whose device failed each get their own code and sentence', async () => {
  const says: Readonly<Record<string, readonly [string, RegExp]>> = {
    'no-key': ['signer-helper-no-key', /baori key:presence/u],
    'device-failed': ['signer-helper-device-failed', /Unlock it or connect it again/u],
    'timed-out': ['signer-helper-timeout', /60 seconds without your confirmation/u],
  }
  for (const [code, [refusal, sentence]] of Object.entries(says)) {
    const at = await bench()
    const helper = await fakeHelper(
      at.folder,
      at.key,
      `out({ ok: false, code: '${code}', sentence: 'The helper says so.' })`,
    )
    const signer = await presenceSigner(at.key, placeOf(at, helper))
    for (const asks of [() => signer.sign(releasePae()), () => installedKey(placeOf(at, helper))])
      await assert.rejects(asks, (error: unknown) => {
        assert.match((error as Error).message, sentence)
        return refusedWith(refusal)(error)
      })
  }
})

// @obligation AC-116
void test('AC-116: the answer of a test build is refused wherever a strict key is read or used', async () => {
  const at = await bench()
  const testBuild = refusedWith('signer-helper-test-build')
  const helper = await fakeHelper(at.folder, at.key, gives(at.key, 'software'))
  await assert.rejects(installedKey(placeOf(at, helper)), testBuild)
  await assert.rejects(presenceStore(at.key, placeOf(at, helper)), testBuild)
  const signs = await fakeHelper(at.folder, at.key, {
    name: 'signs.cjs',
    body: goodBody.replace('ok: true,', "ok: true, store: 'software',"),
  })
  const signer = await presenceSigner(at.key, placeOf(at, signs))
  await assert.rejects(signer.sign(releasePae()), testBuild)
})

// @obligation AC-116
void test('AC-116: a policy takes no strict key in software, and a test key never becomes one', () => {
  const key = fakeKey()
  const input = {
    project: 'P-01M89HTRXP29V1Q0SWGP814FR5',
    environments: [{ name: 'test', reach: { people: [], domains: [], systems: [] } }],
    issuedAt: new Date('2026-11-26T09:00:00Z'),
    expiresAt: new Date('2027-06-26T09:00:00Z'),
  }
  const one = { keyId: key.keyid, publicKey: key.publicKey }
  const real = /real presence key/u
  for (const store of [undefined, 'software'] as const)
    assert.throws(
      () =>
        buildPolicy({
          ...input,
          keys: [{ ...one, scopes: ['strict'], ...(store === undefined ? {} : { store }) }],
        }),
      real,
    )
  const { policy } = buildPolicy({ ...input, keys: [{ ...one, scopes: ['test'] }] })
  assert.throws(
    () =>
      buildPolicy({
        ...input,
        previous: policy,
        keys: [{ ...one, scopes: ['test', 'strict'], store: 'hardware-key' }],
      }),
    real,
  )
  for (const store of ['hardware-key', 'secure-enclave'] as const) {
    const built = buildPolicy({ ...input, keys: [{ ...one, scopes: ['test', 'strict'], store }] })
    assert.equal(built.policy.keys[0]?.store, store)
  }
})

// @obligation AC-113
void test('AC-113: enrolment asks for the one key the helper holds and checks what it gives', async () => {
  const at = await bench()
  const helper = await fakeHelper(at.folder, at.key, gives(at.key, 'hardware-key'))
  assert.deepEqual(await installedKey(placeOf(at, helper)), {
    keyid: at.key.keyid,
    publicKey: at.key.publicKey,
    store: 'hardware-key',
  })
  const line = await readFile(`${helper}.request`, 'utf8')
  assert.deepEqual(JSON.parse(line), { protocol: 1, op: 'public-key' })
  assert.equal(await presenceStore(at.key, placeOf(at, helper)), 'hardware-key')
  const other = fakeKey()
  await assert.rejects(
    presenceStore(other, placeOf(at, helper)),
    refusedWith('signer-helper-key-mismatch'),
  )
  const rsa = fakeKey(2048)
  const wrong: readonly (readonly [string, string])[] = [
    [gives(at.key, undefined), 'signer-helper-reply'],
    [goodBody, 'signer-helper-reply'],
    [gives({ ...at.key, keyid: other.keyid }, 'hardware-key'), 'signer-helper-key-mismatch'],
    [gives(at.key, 'hardware-key', 'rsa-pkcs1v15-sha256'), 'signer-helper-key-mismatch'],
    [gives(rsa, 'hardware-key', 'rsa-pkcs1v15-sha256'), 'signer-helper-reply'],
  ]
  for (const [index, [body, code]] of wrong.entries()) {
    const odd = await fakeHelper(at.folder, at.key, { body, name: `odd-${String(index)}.cjs` })
    await assert.rejects(installedKey(placeOf(at, odd)), refusedWith(code))
  }
})

// @obligation AC-116
void test('AC-116: with several strict keys a test build that holds one is refused too', async () => {
  const at = await bench()
  const keys = [at.key, fakeKey()]
  const { policy } = buildPolicy({
    project: at.project.id,
    environments: [{ name: 'test', reach: { people: [], domains: [], systems: [] } }],
    keys: keys.map((key) => ({
      keyId: key.keyid,
      publicKey: key.publicKey,
      scopes: ['strict'],
      store: 'hardware-key',
    })),
    issuedAt: new Date('2026-11-26T09:00:00Z'),
    expiresAt: new Date('2027-06-26T09:00:00Z'),
  })
  await mkdir(join(at.project.root, '.baori', 'trust'), { recursive: true })
  await writeFile(
    join(at.project.root, '.baori', 'trust', 'trust-policy.json'),
    JSON.stringify(policy),
  )
  const helper = await fakeHelper(at.folder, at.key, gives(at.key, 'software'))
  await assert.rejects(
    policyStrictKey(at.laptop, helper)(at.project),
    refusedWith('signer-helper-test-build'),
  )
})

// @obligation AC-118
void test('AC-118: only on Linux the helper is given the four display variables, and never another one', async () => {
  const display = {
    DISPLAY: ':0',
    WAYLAND_DISPLAY: 'wayland-0',
    XAUTHORITY: '/x',
    XDG_RUNTIME_DIR: '/run',
  }
  for (const platform of ['linux', 'darwin'] as const) {
    const at = await bench()
    const seen = join(at.base, 'seen')
    const env = { HOME: at.base, PATH: '/bin', BAORI_KEY: 'secret', ...display }
    const helper = await fakeHelper(
      at.folder,
      at.key,
      `require("node:fs").writeFileSync(${JSON.stringify(seen)}, JSON.stringify(process.env)); ${gives(at.key, 'hardware-key')}`,
    )
    const laptop = { ...laptopAt(at.base, env), platform }
    await installedKey({ project: at.project, laptop, installed: helper })
    const given = JSON.parse(await readFile(seen, 'utf8')) as Record<string, string>
    for (const own of ['__CF_USER_TEXT_ENCODING', 'NODE_V8_COVERAGE'])
      Reflect.deleteProperty(given, own)
    assert.deepEqual(given, { HOME: at.base, ...(platform === 'linux' ? display : {}) })
  }
})
