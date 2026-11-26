import assert from 'node:assert/strict'
import { mkdir, rm, symlink, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { test } from 'node:test'

import type { ProjectRef } from '../src/seams/signer.js'
import {
  helperVariable,
  installedHelperPath,
  presenceSigner,
  resolveHelper,
  signerChoice,
  signerForScope,
  testKeySigner,
  type Laptop,
} from '../src/signer/index.js'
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
} from './egret/signer-support.js'

interface Bench {
  readonly base: string
  readonly project: ProjectRef
  readonly key: FakeKey
  readonly nowhere: string
}

async function bench(): Promise<Bench> {
  const base = await tempFolder()
  return {
    base,
    project: await projectIn(base),
    key: fakeKey(),
    nowhere: join(base, 'not-installed'),
  }
}

const missing = refusedWith('signer-helper-missing')

// @obligation AC-42
void test('a helper named only on PATH is never run and is refused with signer-helper-missing (AC-42)', async () => {
  const at = await bench()
  const bin = join(at.base, 'bin')
  await mkdir(bin)
  const helper = await fakeHelper(bin, at.key, {
    body: goodBody,
    name: 'baori-presence-helper',
  })
  const laptop = laptopAt(at.base, { PATH: bin })
  await assert.rejects(resolveHelper(at.project, laptop, at.nowhere), missing)
  assert.equal(await helperRan(helper), false)
})

// @obligation AC-42
void test('a helper inside the project folder is never run and is refused with signer-helper-missing (AC-42)', async () => {
  const at = await bench()
  const tools = join(at.project.root, 'tools')
  await mkdir(tools)
  const helper = await fakeHelper(tools, at.key, goodBody)
  const laptop = laptopAt(at.base, { [helperVariable]: helper })
  await assert.rejects(presenceSigner(at.key, { project: at.project, laptop }), missing)
  assert.equal(await helperRan(helper), false)
})

// @obligation AC-42
void test('a helper outside the project that links into it is refused with signer-helper-missing (AC-42)', async () => {
  const at = await bench()
  const helper = await fakeHelper(at.project.root, at.key, goodBody)
  const link = join(at.base, 'linked-helper')
  await symlink(helper, link)
  await assert.rejects(
    resolveHelper(at.project, laptopAt(at.base, { [helperVariable]: link })),
    missing,
  )
})

// @obligation AC-42
void test('BAORI_PRESENCE_HELPER set to a relative path is refused with signer-helper-missing (AC-42)', async () => {
  const at = await bench()
  const installed = await fakeHelper(at.base, at.key, goodBody)
  const laptop = laptopAt(at.base, { [helperVariable]: 'helper.cjs' })
  await assert.rejects(resolveHelper(at.project, laptop, installed), missing)
  assert.equal(await helperRan(installed), false)
})

// @obligation AC-42
void test('an empty BAORI_PRESENCE_HELPER falls to the fixed install location (AC-42)', async () => {
  const at = await bench()
  const installed = await fakeHelper(at.base, at.key, goodBody)
  const laptop = laptopAt(at.base, { [helperVariable]: '' })
  assert.match(await resolveHelper(at.project, laptop, installed), /helper\.cjs$/)
})

// @obligation AC-42
void test('a fixed install location inside the project is refused with signer-helper-missing (AC-42)', async () => {
  const at = await bench()
  const installed = await fakeHelper(at.project.root, at.key, goodBody)
  await assert.rejects(resolveHelper(at.project, laptopAt(at.base), installed), missing)
})

// @obligation AC-42
void test('a helper file that is not executable or is a folder is refused with signer-helper-missing (AC-42)', async () => {
  const at = await bench()
  const plain = join(at.base, 'plain')
  await writeFile(plain, 'x', { mode: 0o644 })
  await assert.rejects(
    resolveHelper(at.project, laptopAt(at.base, { [helperVariable]: plain })),
    missing,
  )
  await assert.rejects(
    resolveHelper(at.project, laptopAt(at.base, { [helperVariable]: at.base })),
    missing,
  )
})

// @obligation AC-42
void test('an operating system with no fixed location has no helper (AC-42)', async () => {
  const at = await bench()
  const freebsd: Laptop = { ...laptopAt(at.base), platform: 'freebsd' }
  assert.equal(installedHelperPath(freebsd), undefined)
  await assert.rejects(resolveHelper(at.project, freebsd), missing)
})

// @obligation AC-42
void test('the fixed install locations are the per-OS ones and never a bare name (AC-42)', () => {
  const on = (platform: NodeJS.Platform, env: Record<string, string> = {}): string | undefined =>
    installedHelperPath({ ...laptopAt('/home/a', env), platform })
  assert.equal(on('darwin'), '/Library/Application Support/Baori/baori-presence-helper')
  assert.equal(on('linux'), '/usr/lib/baori/baori-presence-helper')
  assert.equal(on('win32'), 'C:\\Program Files\\Baori\\baori-presence-helper.exe')
  assert.equal(
    on('win32', { ProgramFiles: 'D:\\Apps' }),
    'D:\\Apps\\Baori\\baori-presence-helper.exe',
  )
  assert.equal(on('win32', { ProgramFiles: 'Apps' }), undefined)
})

// @obligation AC-42
void test('a helper removed after it was found is refused with signer-helper-missing (AC-42)', async () => {
  const at = await bench()
  const helper = await fakeHelper(at.base, at.key, goodBody)
  const laptop = laptopAt(at.base, { [helperVariable]: helper })
  const signer = await presenceSigner(at.key, { project: at.project, laptop })
  await rm(helper)
  await assert.rejects(signer.sign(releasePae()), missing)
})

// @obligation AC-42
void test('a strict-scope release with the test key is refused with signer-strict-test-key (AC-42)', async () => {
  const at = await bench()
  const helper = await fakeHelper(at.base, at.key, goodBody)
  const laptop = laptopAt(at.base, { [helperVariable]: helper })
  const testKey = await testKeySigner(at.project, laptop)
  const choose = signerChoice({
    laptop,
    strictKey: () => Promise.resolve({ keyid: testKey.keyid, publicKey: testKey.publicKey }),
  })
  await assert.rejects(choose('strict', at.project), refusedWith('signer-strict-test-key'))
  assert.equal(await helperRan(helper), false)
})

// @obligation AC-42
void test('a signer without presence is refused for strict scope with signer-strict-test-key (AC-42)', async () => {
  const at = await bench()
  const testKey = await testKeySigner(at.project, laptopAt(at.base))
  assert.throws(() => signerForScope('strict', testKey), refusedWith('signer-strict-test-key'))
  assert.equal(signerForScope('test', testKey), testKey)
})

// @obligation AC-24
void test('the choice signs test scope with the test key and strict scope through the helper (AC-24)', async () => {
  const at = await bench()
  const helper = await fakeHelper(at.base, at.key, goodBody)
  const laptop = laptopAt(at.base, { [helperVariable]: helper })
  const choose = signerChoice({
    laptop,
    installed: at.nowhere,
    strictKey: () => Promise.resolve(at.key),
  })
  const test = await choose('test', at.project)
  const strict = await choose('strict', at.project)
  assert.deepEqual([test.presence, strict.presence, strict.keyid], [false, true, at.key.keyid])
  assert.equal((await strict.sign(releasePae())).length > 0, true)
})

// @obligation AC-24
void test('the choice reads this laptop when none is given (AC-24)', async () => {
  const at = await bench()
  const choose = signerChoice({ installed: at.nowhere, strictKey: () => Promise.resolve(at.key) })
  await assert.rejects(
    choose('strict', { root: at.project.root, id: 'not-a-project' }),
    /project id/,
  )
})
