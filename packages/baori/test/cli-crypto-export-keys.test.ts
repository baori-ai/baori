import assert from 'node:assert/strict'
import {
  createPublicKey,
  generateKeyPairSync,
  sign as nodeSign,
  verify as nodeVerify,
} from 'node:crypto'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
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
const flags = (root: string, name = 'keys.json') =>
  exportKeysFlagsOf(['--to', join(root, name), '--url', 'http://guard.test'], {})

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
    send: (_g: GuardAt, _s: Uint8Array, path: string) => {
      sent.push(path)
      return Promise.resolve({ who: 'ada', keyIds: ['k1:aa', 'k1:bb'] })
    },
    log: (_r: string, line: LogLine) => {
      logs.push(line)
      return Promise.resolve()
    },
    clock: () => new Date('2026-12-08T10:00:00Z'),
  }
  return { root, logs, sent, seams }
}

void test('AC-60: with presence the guard exports and the event logs who and key ids only', async () => {
  // @obligation AC-60
  const { root, logs, sent, seams } = setup()
  const code = await exportKeysCommand(flags(root), keep(root), seams)
  assert.equal(code, 0)
  assert.equal(sent.length, 1)
  assert.deepEqual(Object.keys(logs[0] ?? {}).sort(), ['at', 'event', 'keyIds', 'who'])
  assert.equal(only(logs).event, 'crypto.export-keys')
  assert.deepEqual(only(logs).keyIds, ['k1:aa', 'k1:bb'])
})

void test('AC-60: missing presence writes nothing, sends nothing and logs a refusal', async () => {
  // @obligation AC-60
  const { root, logs, sent, seams } = setup()
  await assert.rejects(
    exportKeysCommand(flags(root), keep(root), { ...seams, signer: () => Promise.resolve(absent) }),
    /needs your presence/u,
  )
  await assert.rejects(
    exportKeysCommand(flags(root), keep(root), {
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

void test('AC-60: an existing path is refused before presence is asked', async () => {
  // @obligation AC-60
  const { root, logs, sent, seams } = setup()
  writeFileSync(join(root, 'keys.json'), 'x')
  let asked = false
  await assert.rejects(
    exportKeysCommand(flags(root), keep(root), {
      ...seams,
      signer: () => {
        asked = true
        return Promise.resolve(present)
      },
    }),
    /already exists/u,
  )
  assert.equal(asked, false)
  assert.equal(sent.length + logs.length, 0)
})

void test('AC-60: a guard refusal is logged as refused and the error is passed on', async () => {
  // @obligation AC-60
  const { root, logs, seams } = setup()
  await assert.rejects(
    exportKeysCommand(flags(root), keep(root), {
      ...seams,
      send: () => Promise.reject(new Error('refused')),
    }),
    /refused/u,
  )
  assert.equal(only(logs).event, 'crypto.export-keys.refused')
})

void test('AC-60: the flags need a new path and the guard address', () => {
  // @obligation AC-60
  assert.throws(() => exportKeysFlagsOf(['--url', 'u'], {}), /takes --to/u)
  assert.throws(() => exportKeysFlagsOf(['--to', 'f'], {}), /needs --url/u)
  assert.throws(() => exportKeysFlagsOf(['--to', 'f', '--x'], {}), /takes --to/u)
})

void test('AC-60: --key reaches the guard as the operator key beside the export path header', async () => {
  // @obligation AC-60
  const root = mkdtempSync(join(tmpdir(), 'baori-export-keys-'))
  const given = exportKeysFlagsOf(
    ['--to', join(root, 'keys.json'), '--url', 'http://guard.test', '--key', 'op-key'],
    {},
  )
  assert.equal(given.key, 'op-key')
  assert.equal(flags(root).key, undefined)
  const seen: { url: string; headers: Headers }[] = []
  const original = globalThis.fetch
  globalThis.fetch = (url: unknown, init?: RequestInit) => {
    seen.push({ url: String(url), headers: new Headers(init?.headers) })
    return Promise.resolve(new Response(JSON.stringify({ who: 'ada', keyIds: ['k1:aa'] })))
  }
  try {
    const { signer, log, clock } = setup().seams
    await exportKeysCommand(given, keep(root), { signer, log, clock })
  } finally {
    globalThis.fetch = original
  }
  const [call] = seen
  assert.ok(call !== undefined && seen.length === 1)
  assert.equal(call.url, 'http://guard.test/api/crypto/export-keys')
  assert.equal(call.headers.get('authorization'), 'Bearer op-key')
  assert.equal(call.headers.get('x-baori-export-path'), join(root, 'keys.json'))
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
  '../../../runtime/cmd/guard/cryptowire/testdata/ts-export-statement.json',
)
const exportType = 'application/vnd.baori.crypto-export.v1+json'

interface Fixture {
  readonly keyid: string
  readonly publicKey: string
  readonly path: string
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

void test('AC-60: the presence helper may sign the export statement and the Go export reads exactly what the CLI signs', async () => {
  // @obligation AC-60
  const fixture = existsSync(fixtureFile)
    ? (JSON.parse(readFileSync(fixtureFile, 'utf8')) as Fixture)
    : undefined
  const at = fixture?.at ?? '2026-12-08T10:00:00.000Z'
  const cwd = '/baori-export-fixture'
  const statements: Uint8Array[] = []
  const { signer, keyid, spki } = helperStandIn(fixture)
  await exportKeysCommand(
    exportKeysFlagsOf(['--to', 'keys.json', '--url', 'http://guard.test'], {}),
    keep(cwd),
    {
      signer: () => Promise.resolve(signer),
      send: (_u, statement) => {
        statements.push(statement)
        return Promise.resolve({ who: 'ada', keyIds: [] })
      },
      log: () => Promise.resolve(),
      clock: () => new Date(at),
    },
  )
  const statement = Buffer.from(statements[0] ?? new Uint8Array()).toString('utf8')
  const path = join(cwd, 'keys.json')
  if (fixture === undefined) {
    mkdirSync(dirname(fixtureFile), { recursive: true })
    writeFileSync(
      fixtureFile,
      `${JSON.stringify({ keyid, publicKey: spki, path, at, statement }, null, 2)}\n`,
    )
    return
  }
  assert.equal(fixture.path, path)
  assert.equal(
    statement,
    fixture.statement,
    'the CLI no longer makes the statement the Go test verifies',
  )
  const envelope = JSON.parse(statement) as { payloadType: string; payload: string }
  assert.equal(envelope.payloadType, exportType)
  assert.deepEqual(JSON.parse(Buffer.from(envelope.payload, 'base64').toString('utf8')), {
    action: 'crypto.export-keys',
    path,
    at,
  })
})
