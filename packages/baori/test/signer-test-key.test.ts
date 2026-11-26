import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import {
  chmod,
  lstat,
  mkdir,
  readdir,
  readFile,
  rm,
  stat,
  symlink,
  writeFile,
} from 'node:fs/promises'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { inspect } from 'node:util'

import {
  dsseBundleOf,
  envelopeOfBundle,
  signEnvelopeWith,
  verifyEnvelope,
} from '@baori/contract/signing'

import type { ProjectRef } from '../src/seams/signer.js'
import { testKeyId, testKeySigner, thisLaptop, type Laptop } from '../src/signer/index.js'
import {
  laptopAt,
  projectIn,
  refusedWith,
  releaseType,
  tempFolder,
} from './egret/signer-support.js'

const keyFolderOf = (home: string, id: string): string => join(home, '.config', 'baori', 'keys', id)

interface Fresh {
  readonly home: string
  readonly project: ProjectRef
  readonly laptop: Laptop
  readonly keyPath: string
}

async function fresh(env: Readonly<Record<string, string>> = {}): Promise<Fresh> {
  const base = await tempFolder()
  const home = join(base, 'home')
  await mkdir(home)
  const project = await projectIn(base)
  return {
    home,
    project,
    laptop: laptopAt(home, env),
    keyPath: join(keyFolderOf(home, project.id), 'test-key.pem'),
  }
}

async function captured<T>(run: () => Promise<T>): Promise<{ value: T; printed: string }> {
  const printed: string[] = []
  const out = process.stdout.write.bind(process.stdout)
  const err = process.stderr.write.bind(process.stderr)
  const keep = (chunk: unknown): boolean => {
    printed.push(String(chunk))
    return true
  }
  process.stdout.write = keep
  process.stderr.write = keep
  try {
    return { value: await run(), printed: printed.join('') }
  } finally {
    process.stdout.write = out
    process.stderr.write = err
  }
}

async function releaseWith(at: Fresh): Promise<{ bundle: Uint8Array; printed: string }> {
  const { value, printed } = await captured(async () => {
    const signer = await testKeySigner(at.project, at.laptop)
    const envelope = await signEnvelopeWith(releaseType, new TextEncoder().encode('{}'), [signer])
    const bundle = dsseBundleOf(envelope, signer.keyid)
    const folder = join(at.project.root, '.baori', 'ship', '1')
    await mkdir(folder, { recursive: true })
    await writeFile(join(folder, 'release.sigstore.json'), bundle)
    return { bundle, said: `${JSON.stringify(signer)}${inspect(signer)}` }
  })
  return { bundle: value.bundle, printed: printed + value.said }
}

// @obligation AC-82
void test('a first test-scope release makes the test key with no prompt and writes its bundle (AC-82)', async () => {
  const at = await fresh()
  await releaseWith(at)
  const written = await readdir(join(at.project.root, '.baori', 'ship', '1'))
  assert.deepEqual(written, ['release.sigstore.json'])
  assert.equal((await lstat(at.keyPath)).isFile(), true)
})

// @obligation AC-24
void test('the test key is mode 0600 in a 0700 folder outside the project (AC-24)', async () => {
  const at = await fresh()
  await releaseWith(at)
  assert.equal((await stat(at.keyPath)).mode & 0o777, 0o600)
  assert.equal((await stat(keyFolderOf(at.home, at.project.id))).mode & 0o777, 0o700)
  assert.equal(at.keyPath.startsWith(at.project.root), false)
})

// @obligation AC-24
void test('nothing printed or returned holds PEM text or the key path (AC-24)', async () => {
  const at = await fresh()
  const { printed } = await releaseWith(at)
  assert.equal(printed.includes('PRIVATE KEY'), false)
  assert.equal(printed.includes('-----BEGIN'), false)
  assert.equal(printed.includes(at.keyPath), false)
  assert.equal(printed.includes(at.home), false)
})

// @obligation AC-24
void test('the test key signature verifies under its public key and no project file holds the key (AC-24)', async () => {
  const at = await fresh()
  const { bundle } = await releaseWith(at)
  const signer = await testKeySigner(at.project, at.laptop)
  const publicKeyPem = `-----BEGIN PUBLIC KEY-----\n${signer.publicKey}\n-----END PUBLIC KEY-----\n`
  const keys = [{ keyid: signer.keyid, scheme: 'ecdsa-p256-sha256' as const, publicKeyPem }]
  const verified = await verifyEnvelope(JSON.stringify(envelopeOfBundle(bundle)), {
    payloadType: releaseType,
    keys,
  })
  assert.equal(verified.ok, true)
  const written = await readFile(
    join(at.project.root, '.baori', 'ship', '1', 'release.sigstore.json'),
    'utf8',
  )
  assert.equal(written.includes('PRIVATE KEY'), false)
})

// @obligation AC-82
void test('a second release signs with the same test key (AC-82)', async () => {
  const at = await fresh()
  const first = await testKeySigner(at.project, at.laptop)
  const second = await testKeySigner(at.project, at.laptop)
  assert.equal(second.keyid, first.keyid)
  assert.equal(first.presence, false)
  assert.match(first.keyid, /^sha256:[0-9a-f]{64}$/)
})

// @obligation AC-24
void test('an absolute XDG_CONFIG_HOME holds the test key (AC-24)', async () => {
  const at = await fresh()
  const config = join(at.home, 'elsewhere')
  await testKeySigner(at.project, laptopAt(at.home, { XDG_CONFIG_HOME: config }))
  const made = await lstat(join(config, 'baori', 'keys', at.project.id, 'test-key.pem'))
  assert.equal(made.isFile(), true)
})

// @obligation AC-24
void test('a relative XDG_CONFIG_HOME is ignored for ~/.config (AC-24)', async () => {
  const at = await fresh({ XDG_CONFIG_HOME: 'project/config' })
  await testKeySigner(at.project, at.laptop)
  assert.equal((await lstat(at.keyPath)).isFile(), true)
})

// @obligation AC-40
void test('a test key file with mode 0644 is refused with signer-key-permissions (AC-40)', async () => {
  const at = await fresh()
  await testKeySigner(at.project, at.laptop)
  await chmod(at.keyPath, 0o644)
  await assert.rejects(testKeySigner(at.project, at.laptop), refusedWith('signer-key-permissions'))
})

// @obligation AC-40
void test('a test key folder open to others is refused with signer-key-permissions (AC-40)', async () => {
  const at = await fresh()
  await testKeySigner(at.project, at.laptop)
  await chmod(keyFolderOf(at.home, at.project.id), 0o755)
  await assert.rejects(testKeySigner(at.project, at.laptop), refusedWith('signer-key-permissions'))
})

// @obligation AC-40
void test('a test key path that is a folder is refused with signer-key-permissions (AC-40)', async () => {
  const at = await fresh()
  await mkdir(at.keyPath, { recursive: true, mode: 0o700 })
  await chmod(keyFolderOf(at.home, at.project.id), 0o700)
  await assert.rejects(testKeySigner(at.project, at.laptop), refusedWith('signer-key-permissions'))
})

// @obligation AC-40
void test('a test key file that is a symlink is refused with signer-key-symlink (AC-40)', async () => {
  const at = await fresh()
  const real = join(at.home, 'real.pem')
  await testKeySigner(at.project, at.laptop)
  await writeFile(real, await readFile(at.keyPath), { mode: 0o600 })
  await rm(at.keyPath)
  await symlink(real, at.keyPath)
  await assert.rejects(testKeySigner(at.project, at.laptop), refusedWith('signer-key-symlink'))
})

// @obligation AC-40
void test('a test key folder that is a symlink is refused with signer-key-symlink (AC-40)', async () => {
  const at = await fresh()
  const real = join(at.home, 'real-folder')
  await mkdir(real, { mode: 0o700 })
  await mkdir(join(at.home, '.config', 'baori', 'keys'), { recursive: true })
  await symlink(real, keyFolderOf(at.home, at.project.id))
  await assert.rejects(testKeySigner(at.project, at.laptop), refusedWith('signer-key-symlink'))
})

// @obligation AC-40
void test('a test key path inside the project is refused with signer-key-in-project and nothing is made (AC-40)', async () => {
  const at = await fresh()
  const inside = laptopAt(at.home, { XDG_CONFIG_HOME: join(at.project.root, 'config') })
  await assert.rejects(testKeySigner(at.project, inside), refusedWith('signer-key-in-project'))
  assert.deepEqual(await readdir(at.project.root), ['.baori'])
})

// @obligation AC-40
void test('a key folder linked into the project is refused with signer-key-in-project (AC-40)', async () => {
  const at = await fresh()
  await mkdir(join(at.home, '.config'))
  await symlink(at.project.root, join(at.home, '.config', 'baori'))
  await assert.rejects(testKeySigner(at.project, at.laptop), refusedWith('signer-key-in-project'))
})

// @obligation AC-40
void test('the project folder itself as the key path is refused with signer-key-in-project (AC-40)', async () => {
  const at = await fresh()
  const project = { root: keyFolderOf(at.home, at.project.id), id: at.project.id }
  await assert.rejects(testKeySigner(project, at.laptop), refusedWith('signer-key-in-project'))
})

const quietRefusal = (at: Fresh) => (error: unknown) => {
  const sentence = (error as Error).message
  return !sentence.includes(at.home) && sentence.endsWith('then sign again.')
}

// @obligation AC-40
void test('a test key file that is not a P-256 key is refused without its path (AC-40)', async () => {
  const at = await fresh()
  await testKeySigner(at.project, at.laptop)
  const rsa = generateKeyPairSync('rsa', { modulusLength: 2048 }).privateKey
  await writeFile(at.keyPath, rsa.export({ type: 'pkcs8', format: 'pem' }))
  await assert.rejects(testKeySigner(at.project, at.laptop), quietRefusal(at))
})

// @obligation AC-40
void test('a test key file that is not PEM is refused without its path (AC-40)', async () => {
  const at = await fresh()
  await testKeySigner(at.project, at.laptop)
  await writeFile(at.keyPath, 'not a key')
  await assert.rejects(testKeySigner(at.project, at.laptop), quietRefusal(at))
})

// @obligation AC-40
void test('a test key file the person cannot read is refused without its path (AC-40)', async () => {
  const at = await fresh()
  await testKeySigner(at.project, at.laptop)
  await chmod(at.keyPath, 0o000)
  await assert.rejects(testKeySigner(at.project, at.laptop), quietRefusal(at))
})

// @obligation AC-40
void test('a keys folder the person cannot open is refused without its path (AC-40)', async () => {
  const at = await fresh()
  const keys = join(at.home, '.config', 'baori', 'keys')
  await mkdir(keys, { recursive: true })
  await chmod(keys, 0o000)
  await assert.rejects(testKeySigner(at.project, at.laptop), quietRefusal(at))
  await assert.rejects(testKeyId(at.project, at.laptop), quietRefusal(at))
  await chmod(keys, 0o700)
})

// @obligation AC-40
void test('a key folder the person cannot write is refused without its path (AC-40)', async () => {
  const at = await fresh()
  await mkdir(join(at.home, '.config', 'baori', 'keys'), { recursive: true })
  await mkdir(keyFolderOf(at.home, at.project.id), { mode: 0o500 })
  await assert.rejects(testKeySigner(at.project, at.laptop), quietRefusal(at))
})

// @obligation AC-40
void test('a project id that is not P- and a ULID is refused before any path is made (AC-40)', async () => {
  const at = await fresh()
  const project = { root: at.project.root, id: '../P-01M89HTRXP29V1Q0SWGP814FR5' }
  await assert.rejects(testKeySigner(project, at.laptop), quietRefusal(at))
})

// @obligation AC-40
void test('Windows keeps no POSIX modes, so a 0644 test key is read there (AC-40)', async () => {
  const at = await fresh()
  await testKeySigner(at.project, at.laptop)
  await chmod(at.keyPath, 0o644)
  const windows: Laptop = { ...at.laptop, platform: 'win32' }
  assert.equal((await testKeySigner(at.project, windows)).presence, false)
})

// @obligation AC-24
void test('testKeyId names the test key when there is one and makes none when there is not (AC-24)', async () => {
  const at = await fresh()
  assert.equal(await testKeyId(at.project, at.laptop), undefined)
  await assert.rejects(lstat(join(at.home, '.config')))
  const signer = await testKeySigner(at.project, at.laptop)
  assert.equal(await testKeyId(at.project, at.laptop), signer.keyid)
})

// @obligation AC-24
void test('this laptop reads the person home folder and operating system (AC-24)', () => {
  const laptop = thisLaptop()
  assert.equal(laptop.home, homedir())
  assert.equal(laptop.platform, process.platform)
  assert.equal(laptop.env('BAORI_NO_SUCH_VARIABLE'), undefined)
})

// @obligation AC-24
// @obligation AC-82
void test('two signers made at once share one whole key and leave no temporary file behind (AC-24, AC-82)', async () => {
  const at = await fresh()
  const [one, two] = await Promise.all([
    testKeySigner(at.project, at.laptop),
    testKeySigner(at.project, at.laptop),
  ])
  assert.equal(one.keyid, two.keyid)
  const folder = keyFolderOf(at.home, at.project.id)
  assert.deepEqual(await readdir(folder), ['test-key.pem'])
  const pem = await readFile(at.keyPath, 'utf8')
  assert.ok(pem.endsWith('-----\n') && pem.split('\n').length > 3)
  assert.equal((await stat(at.keyPath)).mode & 0o777, 0o600)
})
