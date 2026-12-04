import assert from 'node:assert/strict'
import { existsSync, realpathSync } from 'node:fs'
import { mkdir, readdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { test } from 'node:test'
import { setImmediate } from 'node:timers/promises'

import { pae, signEnvelopeWith, verifyEnvelope } from '@baori/contract/signing'

import { startsAsProgram } from '../src/helper-run.js'
import type { ProjectRef, Signer } from '../src/types.js'
import { helperReplyBytes, helperWaitMs, presenceSigner, type PresenceKey } from '../src/index.js'
import {
  fakeHelper,
  fakeKey,
  goodBody,
  helperRan,
  laptopAt,
  projectIn,
  refusedWith,
  releasePae,
  releaseType,
  tempFolder,
  type FakeKey,
} from './signer-support.js'

interface Bench {
  readonly base: string
  readonly project: ProjectRef
  readonly key: FakeKey
}

async function bench(rsaBits?: number): Promise<Bench> {
  const base = await tempFolder()
  return { base, project: await projectIn(base), key: fakeKey(rsaBits) }
}

async function signerWith(
  at: Bench,
  body: string,
  presence: PresenceKey = at.key,
): Promise<Signer> {
  const helper = await fakeHelper(at.base, at.key, body)
  const laptop = laptopAt(at.base, { BAORI_PRESENCE_HELPER: helper, HOME: at.base })
  return presenceSigner(presence, { project: at.project, laptop, installed: undefined })
}

async function releaseInto(at: Bench, signer: Signer): Promise<void> {
  const envelope = await signEnvelopeWith(releaseType, new TextEncoder().encode('{}'), [signer])
  const folder = join(at.project.root, '.baori', 'ship', '1')
  await mkdir(folder, { recursive: true })
  await writeFile(join(folder, 'release.json'), JSON.stringify(envelope))
}

async function refused(body: string, code: string): Promise<Bench> {
  const at = await bench()
  const signer = await signerWith(at, body)
  await assert.rejects(releaseInto(at, signer), (error: unknown) => {
    const sentence = (error as Error).message
    return refusedWith(code)(error) && sentence.endsWith('.') && !sentence.includes('\u2014')
  })
  assert.deepEqual(await readdir(join(at.project.root, '.baori')), [])
  return at
}

// @obligation AC-24
void test('a strict release signs through the helper and its signature verifies (AC-24)', async () => {
  const at = await bench()
  const signer = await signerWith(at, goodBody)
  await releaseInto(at, signer)
  const raw = await readFile(join(at.project.root, '.baori', 'ship', '1', 'release.json'), 'utf8')
  const keys = [
    {
      keyid: at.key.keyid,
      scheme: 'ecdsa-p256-sha256' as const,
      publicKeyPem: at.key.publicKeyPem,
    },
  ]
  assert.equal((await verifyEnvelope(raw, { payloadType: releaseType, keys })).ok, true)
  assert.equal(signer.presence, true)
})

// @obligation AC-24
void test('the helper gets one protocol request line naming the key, payload type and PAE (AC-24)', async () => {
  const at = await bench()
  const signer = await signerWith(at, goodBody)
  await signer.sign(releasePae())
  const line = await readFile(join(at.base, 'helper.cjs.request'), 'utf8')
  assert.deepEqual(JSON.parse(line), {
    protocol: 1,
    op: 'sign',
    key_id: at.key.keyid,
    payload_type: releaseType,
    pae_base64: Buffer.from(releasePae()).toString('base64'),
  })
  assert.equal(line.endsWith('}\n'), true)
})

// @obligation AC-24
void test('an RSA 2048 strict key signs with RSA PKCS1 v1.5 through the helper (AC-24)', async () => {
  const at = await bench(2048)
  const body =
    "out({ ok: true, key_id: request.key_id, scheme: 'rsa-pkcs1v15-sha256', signature_base64: crypto.sign('sha256', pae, KEY).toString('base64') })"
  const signer = await signerWith(at, body)
  assert.equal(signer.scheme, 'rsa-pkcs1v15-sha256')
  assert.equal((await signer.sign(releasePae())).length, 256)
})

// @obligation AC-41
void test('a helper that is missing is refused with signer-helper-missing (AC-41)', async () => {
  const at = await bench()
  const laptop = laptopAt(at.base, { BAORI_PRESENCE_HELPER: join(at.base, 'no-helper') })
  await assert.rejects(
    presenceSigner(at.key, { project: at.project, laptop }),
    refusedWith('signer-helper-missing'),
  )
})

// @obligation AC-41
void test('a helper file that is not a program is refused with signer-helper-missing, naming the path (AC-41)', async () => {
  const at = await bench()
  const helper = join(at.base, 'not-a-program')
  await writeFile(helper, 'not a program', { mode: 0o755 })
  const laptop = laptopAt(at.base, { BAORI_PRESENCE_HELPER: helper })
  const signer = await presenceSigner(at.key, { project: at.project, laptop })
  await assert.rejects(
    signer.sign(releasePae()),
    (error: unknown) =>
      refusedWith('signer-helper-missing')(error) &&
      (error as Error).message ===
        `The file at ${realpathSync(helper)} is not a program, so Baori did not run it as the presence helper. Install the helper there, or set BAORI_PRESENCE_HELPER to its absolute path outside the project.`,
  )
})

// @obligation AC-41
void test('AC-41: a plain text helper is refused before it starts, so Linux never hands it to /bin/sh', async () => {
  const at = await bench()
  const marker = join(at.base, 'ran-by-sh')
  const helper = join(at.base, 'shell-text')
  await writeFile(helper, `touch ${marker}\n`, { mode: 0o755 })
  assert.equal(startsAsProgram(helper), false)
  const laptop = laptopAt(at.base, { BAORI_PRESENCE_HELPER: helper })
  const signer = await presenceSigner(at.key, { project: at.project, laptop })
  await assert.rejects(
    signer.sign(releasePae()),
    (error: unknown) =>
      refusedWith('signer-helper-missing')(error) &&
      (error as Error).message ===
        `The file at ${realpathSync(helper)} is not a program, so Baori did not run it as the presence helper. Install the helper there, or set BAORI_PRESENCE_HELPER to its absolute path outside the project.`,
  )
  assert.equal(existsSync(marker), false)
  for (const head of ['#!/bin/sh\n', '\x7fELF', 'MZ', '\xcf\xfa\xed\xfe', '\xca\xfe\xba\xbe']) {
    await writeFile(helper, Buffer.from(head, 'latin1'))
    assert.equal(startsAsProgram(helper), true, JSON.stringify(head))
  }
  assert.equal(startsAsProgram(join(at.base, 'absent')), true)
})

const cases: readonly { name: string; body: string; code: string }[] = [
  { name: 'exits non-zero', body: 'process.exit(3)', code: 'signer-helper-exit' },
  { name: 'crashes', body: "process.kill(process.pid, 'SIGKILL')", code: 'signer-helper-exit' },
  {
    name: 'replies malformed JSON',
    body: "process.stdout.write('{not json\\n')",
    code: 'signer-helper-reply',
  },
  { name: 'replies nothing', body: '', code: 'signer-helper-reply' },
  {
    name: 'replies bytes that are not UTF-8',
    body: 'process.stdout.write(Buffer.from([0xff, 0x0a]))',
    code: 'signer-helper-reply',
  },
  {
    name: 'replies with an extra field',
    body: "out({ ok: true, key_id: request.key_id, scheme: 'ecdsa-p256-sha256', signature_base64: signed(pae), extra: 1 })",
    code: 'signer-helper-reply',
  },
  {
    name: 'replies two lines',
    body: `${goodBody}; ${goodBody}`,
    code: 'signer-helper-reply',
  },
  {
    name: 'replies a public key to a sign request',
    body: "out({ ok: true, key_id: request.key_id, scheme: 'ecdsa-p256-sha256', public_key_base64: 'AAAA' })",
    code: 'signer-helper-reply',
  },
  {
    name: 'refuses with no-key',
    body: "out({ ok: false, code: 'no-key', sentence: 'No key.' })",
    code: 'signer-helper-reply',
  },
  {
    name: 'replies with another key id',
    body: `out({ ok: true, key_id: 'sha256:${'0'.repeat(64)}', scheme: 'ecdsa-p256-sha256', signature_base64: signed(pae) })`,
    code: 'signer-helper-key-mismatch',
  },
  {
    name: 'replies with another scheme',
    body: "out({ ok: true, key_id: request.key_id, scheme: 'rsa-pkcs1v15-sha256', signature_base64: signed(pae) })",
    code: 'signer-helper-key-mismatch',
  },
  {
    name: 'replies with a signature that does not verify',
    body: "out({ ok: true, key_id: request.key_id, scheme: 'ecdsa-p256-sha256', signature_base64: signed(Buffer.from('other')) })",
    code: 'signer-helper-key-mismatch',
  },
  {
    name: 'reports a cancel',
    body: "out({ ok: false, code: 'cancelled', sentence: 'You cancelled.' })",
    code: 'signer-cancelled',
  },
]

for (const one of cases) {
  // @obligation AC-41
  void test(`a helper that ${one.name} is refused with ${one.code} and nothing is written (AC-41)`, async () => {
    await refused(one.body, one.code)
  })
}

// @obligation AC-41
void test('a reply over 64 KiB is refused with signer-helper-reply and the helper is stopped (AC-41)', async () => {
  const body = `process.stdout.write('a'.repeat(${String(helperReplyBytes + 2)})); setInterval(() => undefined, 1000)`
  await refused(body, 'signer-helper-reply')
})

// @obligation AC-41
void test('a reply of exactly 64 KiB is read, and refused only for its content (AC-41)', async () => {
  const body = `process.stdout.write('a'.repeat(${String(helperReplyBytes)}) + '\\n')`
  await refused(body, 'signer-helper-reply')
})

const settled = async (pending: Promise<unknown>): Promise<boolean> => {
  let done = false
  void pending.then(
    () => (done = true),
    () => (done = true),
  )
  await setImmediate()
  return done
}

// @obligation AC-41
void test('a helper that never replies is stopped at 60 seconds with signer-helper-timeout (AC-41)', async (t) => {
  const at = await bench()
  const signer = await signerWith(at, 'setInterval(() => undefined, 1000)')
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const pending = signer.sign(releasePae())
  t.mock.timers.tick(helperWaitMs - 1000)
  assert.equal(await settled(pending), false)
  t.mock.timers.tick(1000)
  await assert.rejects(pending, refusedWith('signer-helper-timeout'))
  assert.equal(helperWaitMs, 60_000)
})

// @obligation AC-41
void test('a reply one second before the 60 seconds is used (AC-41)', async (t) => {
  const at = await bench()
  const signer = await signerWith(at, goodBody)
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const pending = signer.sign(releasePae())
  t.mock.timers.tick(helperWaitMs - 1000)
  assert.equal((await pending).length > 0, true)
})

// @obligation AC-41
void test('a strict key whose id is not the digest of its public key is refused before the helper runs (AC-41)', async () => {
  const at = await bench()
  const other = fakeKey()
  await assert.rejects(
    signerWith(at, goodBody, { keyid: other.keyid, publicKey: at.key.publicKey }),
    refusedWith('signer-helper-key-mismatch'),
  )
  assert.equal(await helperRan(join(at.base, 'helper.cjs')), false)
})

// @obligation AC-41
void test('a strict key that is not a public key is refused with signer-helper-key-mismatch (AC-41)', async () => {
  const at = await bench()
  const { keyIdOf } = await import('../src/index.js')
  const junk = Buffer.from('not a key')
  await assert.rejects(
    signerWith(at, goodBody, { keyid: keyIdOf(junk), publicKey: junk.toString('base64') }),
    refusedWith('signer-helper-key-mismatch'),
  )
})

// @obligation AC-41
void test('a strict RSA key under 2048 bits is refused with signer-helper-key-mismatch (AC-41)', async () => {
  const at = await bench(1024)
  await assert.rejects(signerWith(at, goodBody), refusedWith('signer-helper-key-mismatch'))
})

// @obligation AC-41
void test('PAE bytes of a payload type Baori does not sign are refused before the helper runs (AC-41)', async () => {
  const at = await bench()
  const signer = await signerWith(at, goodBody)
  await assert.rejects(signer.sign(pae('text/plain', new Uint8Array([1]))), /presence helper/)
  await assert.rejects(signer.sign(new TextEncoder().encode('not pae')), /presence helper/)
  assert.equal(await helperRan(join(at.base, 'helper.cjs')), false)
})

// @obligation AC-41
void test('a helper that stops before reading a large request is refused with signer-helper-exit (AC-41)', async () => {
  const at = await bench()
  const helper = join(at.base, 'early.cjs')
  await writeFile(helper, `#!${process.execPath}\nprocess.exit(4)\n`, { mode: 0o755 })
  const laptop = laptopAt(at.base, { BAORI_PRESENCE_HELPER: helper })
  const signer = await presenceSigner(at.key, { project: at.project, laptop })
  const large = pae(releaseType, new Uint8Array(1_000_000))
  await assert.rejects(signer.sign(large), refusedWith('signer-helper-exit'))
})
