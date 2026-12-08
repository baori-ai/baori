import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { digestOf, keySigner } from '@baori/contract/signing'

import {
  exportKeysCommand,
  exportKeysFlagsOf,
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
    send: (_u: string, _s: Uint8Array, path: string) => {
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
