import assert from 'node:assert/strict'
import {
  createPublicKey,
  generateKeyPairSync,
  sign as nodeSign,
  verify as nodeVerify,
} from 'node:crypto'
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

import { checkSignerRequest } from '@baori/contract'
import { digestOf, keySigner } from '@baori/contract/signing'

import {
  exportKeysCommand,
  exportKeysFlagsOf,
  type GuardAt,
  type LogLine,
} from '../src/cli/crypto/export-keys-command.js'
import { keep } from './cli-support.js'

const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
const base = {
  keyid: digestOf(pair.publicKey.export({ type: 'spki', format: 'der' })),
  scheme: 'ecdsa-p256-sha256' as const,
  privateKey: pair.privateKey,
}
const present = { ...keySigner(base), presence: true }
const absent = { ...keySigner(base), presence: false }
const flags = (name = 'keys.json') =>
  exportKeysFlagsOf(['--name', name, '--url', 'http://guard.test'], {})
const written = '/var/lib/baori/crypto/exports/keys.json'

/** The one line a run wrote. */
const only = (logs: LogLine[]): LogLine => {
  const line = logs[0]
  assert.ok(line)
  return line
}

const setup = () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-export-keys-'))
  const logs: LogLine[] = []
  const sent: string[] = []
  const seams = {
    signer: () => Promise.resolve(present),
    send: (_g: GuardAt, _s: Uint8Array, name: string) => {
      sent.push(name)
      return Promise.resolve({ who: 'ada', keyIds: ['k1:aa', 'k1:bb'], path: written })
    },
    log: (_r: string, line: LogLine) => {
      logs.push(line)
      return Promise.resolve()
    },
    clock: () => new Date('2026-12-08T10:00:00Z'),
  }
  return { root, logs, sent, seams }
}

// @obligation AC-60
void test('AC-60: with presence the guard exports and the event logs who and key ids only', async () => {
  const { root, logs, sent, seams } = setup()
  const io = keep(root)
  const code = await exportKeysCommand(flags(), io, seams)
  assert.equal(code, 0)
  assert.deepEqual(sent, ['keys.json'])
  assert.match(io.lines.join('\n'), /to \/var\/lib\/baori\/crypto\/exports\/keys\.json /u)
  assert.deepEqual(Object.keys(logs[0] ?? {}).sort(), ['at', 'event', 'keyIds', 'who'])
  assert.equal(only(logs).event, 'crypto.export-keys')
  assert.deepEqual(only(logs).keyIds, ['k1:aa', 'k1:bb'])
})

// @obligation AC-60
void test('AC-60: missing presence writes nothing, sends nothing and logs a refusal', async () => {
  const { root, logs, sent, seams } = setup()
  await assert.rejects(
    exportKeysCommand(flags(), keep(root), { ...seams, signer: () => Promise.resolve(absent) }),
    /needs your presence/u,
  )
  await assert.rejects(
    exportKeysCommand(flags(), keep(root), {
      ...seams,
      signer: () => Promise.reject(new Error('declined')),
    }),
    /needs your presence/u,
  )
  assert.equal(sent.length, 0)
  assert.equal(logs.length, 2)
  assert.equal(only(logs).event, 'crypto.export-keys.refused')
  assert.deepEqual(only(logs).keyIds, [])
})

// @obligation AC-60
void test('AC-60: a name that is not a plain file name is refused before presence is asked and nothing is written', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-export-keys-'))
  for (const name of [
    '../keys.json',
    join(root, 'keys.json'),
    'sub/keys.json',
    'sub\\keys.json',
    'k'.repeat(129),
    'keys.',
    '..',
    '.hidden',
  ]) {
    assert.throws(
      () => exportKeysFlagsOf(['--name', name, '--url', 'http://guard.test'], {}),
      /plain file name such as keys-2026-12-08\.json/u,
      name,
    )
  }
  assert.throws(() => exportKeysFlagsOf(['--name', '', '--url', 'u'], {}), /takes --name/u)
  assert.equal(
    exportKeysFlagsOf(['--name', 'k'.repeat(128), '--url', 'u'], {}).name,
    'k'.repeat(128),
  )
  assert.deepEqual(readdirSync(root), [])
})

// @obligation AC-60
void test('AC-60: a guard refusal is logged as refused and the error is passed on', async () => {
  const { root, logs, seams } = setup()
  await assert.rejects(
    exportKeysCommand(flags(), keep(root), {
      ...seams,
      send: () => Promise.reject(new Error('refused')),
    }),
    /refused/u,
  )
  assert.equal(only(logs).event, 'crypto.export-keys.refused')
})

// @obligation AC-60
void test('AC-60: the flags need a new file name and the guard address', () => {
  assert.throws(() => exportKeysFlagsOf(['--url', 'u'], {}), /takes --name/u)
  assert.throws(() => exportKeysFlagsOf(['--name', 'f'], {}), /needs --url/u)
  assert.throws(() => exportKeysFlagsOf(['--name', 'f', '--x'], {}), /takes --name/u)
  assert.throws(() => exportKeysFlagsOf(['--to', 'f', '--url', 'u'], {}), /takes --name/u)
})

// @obligation AC-60
void test('AC-60: --key reaches the guard as the operator key beside the export name header, and the reply path is printed', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-export-keys-'))
  const given = exportKeysFlagsOf(
    ['--name', 'keys.json', '--url', 'http://guard.test', '--key', 'op-key'],
    {},
  )
  assert.equal(given.key, 'op-key')
  assert.equal(flags().key, undefined)
  const seen: { url: string; headers: Headers }[] = []
  const original = globalThis.fetch
  globalThis.fetch = (url: unknown, init?: RequestInit) => {
    seen.push({ url: String(url), headers: new Headers(init?.headers) })
    return Promise.resolve(
      new Response(JSON.stringify({ who: 'ada', keyIds: ['k1:aa'], path: written })),
    )
  }
  const io = keep(root)
  try {
    const { signer, log, clock } = setup().seams
    await exportKeysCommand(given, io, { signer, log, clock })
  } finally {
    globalThis.fetch = original
  }
  const [call] = seen
  assert.ok(call !== undefined && seen.length === 1)
  assert.equal(call.url, 'http://guard.test/api/crypto/export-keys')
  assert.equal(call.headers.get('authorization'), 'Bearer op-key')
  assert.equal(call.headers.get('x-baori-export-name'), 'keys.json')
  assert.equal(call.headers.get('x-baori-export-path'), null)
  assert.match(io.lines.join('\n'), new RegExp(`to ${written.replaceAll('.', '\\.')} `, 'u'))
})

// @obligation AC-60
void test("AC-60: the guard's refusal sentence is passed on and nothing is written", async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-export-keys-'))
  const original = globalThis.fetch
  const sentence = 'the file keys.json already exists; name a new file for the key export'
  globalThis.fetch = () =>
    Promise.resolve(new Response(JSON.stringify({ error: sentence }), { status: 409 }))
  try {
    const { signer, log, clock } = setup().seams
    await assert.rejects(
      exportKeysCommand(flags(), keep(root), { signer, log, clock }),
      (error: Error) =>
        error.message.includes(sentence) && error.message.includes('nothing was written'),
    )
    globalThis.fetch = () => Promise.reject(new Error('unreachable'))
    await assert.rejects(
      exportKeysCommand(flags(), keep(root), { signer, log, clock }),
      /the guard did not export the keys; nothing was written/u,
    )
  } finally {
    globalThis.fetch = original
  }
  assert.deepEqual(readdirSync(root), [])
})

/**
 * The statement the CLI signs through the presence helper, as the Go key export reads it: the Go test
 * (runtime/cmd/guard/cryptowire, TestATSSignedExportStatementVerifiesUnderThePolicyPresenceKey) verifies this fixture.
 * With no fixture yet, a fresh P-256 key signs, as the helper does (DER over the exact PAE bytes), and the fixture is
 * written. With one, the run proves the CLI still makes exactly its statement: the helper stand-in hands back the
 * fixture's signature only when it verifies over the PAE the CLI asked to sign.
 */
const fixtureFile = join(
  import.meta.dirname,
  '../../contract/conformance/signing/export-statement/statement.json',
)
const exportType = 'application/vnd.baori.crypto-export.v1+json'

interface Fixture {
  readonly keyid: string
  readonly publicKey: string
  readonly name: string
  readonly at: string
  readonly statement: string
}

const helperStandIn = (fixture: Fixture | undefined) => {
  const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
  const spki =
    fixture?.publicKey ?? pair.publicKey.export({ type: 'spki', format: 'der' }).toString('base64')
  const der = Buffer.from(spki, 'base64')
  const keyid = fixture?.keyid ?? digestOf(der)
  const sig = (fixture === undefined ? undefined : signatureIn(fixture)) ?? Buffer.alloc(0)
  const signer = {
    keyid,
    scheme: 'ecdsa-p256-sha256' as const,
    presence: true,
    sign: (bytes: Uint8Array): Promise<Uint8Array> => {
      assert.ok(
        checkSignerRequest(requestOf(keyid, bytes)).ok,
        'the helper protocol refuses the statement',
      )
      if (fixture === undefined)
        return Promise.resolve(
          nodeSign('sha256', bytes, { key: pair.privateKey, dsaEncoding: 'der' }),
        )
      const key = createPublicKey({ key: der, format: 'der', type: 'spki' })
      assert.ok(
        nodeVerify('sha256', bytes, { key, dsaEncoding: 'der' }, sig),
        'the CLI asked to sign other bytes',
      )
      return Promise.resolve(new Uint8Array(sig))
    },
  }
  return { signer, keyid, spki }
}

const requestOf = (keyid: string, bytes: Uint8Array) => ({
  protocol: 1,
  op: 'sign',
  key_id: keyid,
  payload_type: exportType,
  pae_base64: Buffer.from(bytes).toString('base64'),
})

const signatureIn = (fixture: Fixture): Buffer | undefined => {
  const envelope = JSON.parse(fixture.statement) as { signatures?: { sig?: string }[] }
  const sig = envelope.signatures?.[0]?.sig
  return sig === undefined ? undefined : Buffer.from(sig, 'base64')
}

// @obligation AC-60
void test('AC-60: the presence helper may sign the export statement and the Go export reads exactly what the CLI signs', async () => {
  const fixture = existsSync(fixtureFile)
    ? (JSON.parse(readFileSync(fixtureFile, 'utf8')) as Fixture)
    : undefined
  const at = fixture?.at ?? '2026-12-08T10:00:00.000Z'
  const cwd = '/baori-export-fixture'
  const statements: Uint8Array[] = []
  const { signer, keyid, spki } = helperStandIn(fixture)
  await exportKeysCommand(
    exportKeysFlagsOf(['--name', 'keys.json', '--url', 'http://guard.test'], {}),
    keep(cwd),
    {
      signer: () => Promise.resolve(signer),
      send: (_u, statement) => {
        statements.push(statement)
        return Promise.resolve({ who: 'ada', keyIds: [], path: written })
      },
      log: () => Promise.resolve(),
      clock: () => new Date(at),
    },
  )
  const statement = Buffer.from(statements[0] ?? new Uint8Array()).toString('utf8')
  const name = 'keys.json'
  if (fixture === undefined) {
    mkdirSync(dirname(fixtureFile), { recursive: true })
    writeFileSync(
      fixtureFile,
      `${JSON.stringify({ keyid, publicKey: spki, name, at, statement }, null, 2)}\n`,
    )
    return
  }
  assert.equal(fixture.name, name)
  assert.equal(
    statement,
    fixture.statement,
    'the CLI no longer makes the statement the Go test verifies',
  )
  const envelope = JSON.parse(statement) as { payloadType: string; payload: string }
  assert.equal(envelope.payloadType, exportType)
  assert.deepEqual(JSON.parse(Buffer.from(envelope.payload, 'base64').toString('utf8')), {
    action: 'crypto.export-keys',
    name,
    at,
  })
})
