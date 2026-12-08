/**
 * The two-lock, signed-request and enrolment vectors (FR-25, FR-48, FR-49, FR-51, FR-52), built from the locks section
 * of conformance/signing/cases.json with the lock test keys. They are check-only: ECDSA and ML-DSA signatures are
 * randomized, so every run writes new signatures over the same cases, and Go and Node only verify them.
 */
import type * as crypto from 'node:crypto'

import { jobsFor } from '../src/crypto/jobs.js'
import { loadCryptoSuite } from '../src/crypto/suite.js'
import {
  b64,
  kept,
  makeLockKey,
  NOW,
  requestCase,
  twoLockCase,
  type RequestSource,
  type Source,
  type TwoLockSource,
  recordOf,
  secretOf,
  signBy,
  spkiOf,
  type Lock,
  type LockSpec,
} from './signing-kit-keys.js'

const suite = loadCryptoSuite()
const jobs = jobsFor(suite)

interface WireSource extends Source {
  suite: string
  sent_suite?: string
  sent_kid?: string
  sent_body?: string
  key?: string
  issued_offset?: number
  wrong_secret?: boolean
}
/** The locks section of cases.json. */
export interface LocksSource {
  descriptions: { two_locks: string; signed_request: string; enrol: string }
  keys: Record<string, LockSpec>
  two_locks: TwoLockSource[]
  requests: RequestSource[]
  signed_request: WireSource[]
  enrol: WireSource[]
}
type LockOf = (name: string) => Lock

function signedRequestCase(one: WireSource, lockOf: LockOf): Source {
  const lock = lockOf(one.key ?? 'request-ecdsa')
  const body = '{"run":"r-1"}'
  const now = Date.parse(NOW) / 1000
  const bodyHash = Buffer.from(jobs.digest(Buffer.from(body))).toString('hex')
  const head = {
    method: 'POST',
    path: '/v1/egret/sync',
    body_hash: bodyHash,
    issued: now + (one.issued_offset ?? 0),
    nonce: `n-${one.name}`,
  }
  const lines = [...Object.values(head).map(String), `suite:${one.suite}`, `kid:${lock.record.kid}`]
  const canonical = lines.join('\n')
  const value = b64(signBy(lock, Buffer.from(canonical)))
  const sentSuite = one.sent_suite ?? one.suite
  const kid = lockOf(one.sent_kid ?? lock.name).record.kid
  const header = JSON.stringify({
    ...head,
    ...(sentSuite !== '' && { suite: sentSuite }),
    kid,
    value,
  })
  const recipe = ['suite', 'sent_suite', 'sent_kid', 'sent_body', 'key', 'issued_offset']
  return { ...kept(one, recipe), now, body: one.sent_body ?? body, signed_text: canonical, header }
}

const SECRET_TEXT = 'fake enrol secret, never real'
const SECRET = Buffer.from(SECRET_TEXT)

function enrolCase(one: WireSource, lockOf: LockOf): Source {
  const der = spkiOf(lockOf('request-ecdsa').key)
  const input = Buffer.concat([der, Buffer.from(`\n${one.suite}`)])
  const secret = one.wrong_secret === true ? Buffer.from('another fake secret, never real') : SECRET
  const proof = b64(jobs.mac({ kid: 'enrol-test', key: secretOf(secret) }, input))
  const sentSuite = one.sent_suite ?? one.suite
  const suiteField = sentSuite === '' ? {} : { suite: sentSuite }
  const request = {
    code: `ENROL-${one.name}`,
    public_key: der.toString('base64'),
    ...suiteField,
    proof,
  }
  return {
    ...kept(one, ['suite', 'sent_suite', 'wrong_secret']),
    secret_text: SECRET_TEXT,
    request,
    proof_input: b64(input),
  }
}

/** The lock test keys by name, from the stored keys; a missing one is made and added to them. */
function locksOf(specs: Record<string, LockSpec>, keys: Map<string, crypto.KeyObject>): LockOf {
  const locks = new Map<string, Lock>()
  for (const [name, spec] of Object.entries(specs)) {
    const key = keys.get(name) ?? makeLockKey(spec)
    keys.set(name, key)
    locks.set(name, { ...spec, name, key, record: recordOf(spec, key) })
  }
  return (name) => {
    const lock = locks.get(name)
    if (lock === undefined) throw new Error(`Add the lock key ${name} to cases.json locks.keys.`)
    return lock
  }
}

/** The lock vector files by path under conformance/, made from the locks section and the stored keys. */
export function lockKits(
  source: LocksSource,
  keys: Map<string, crypto.KeyObject>,
): Record<string, unknown> {
  const lockOf = locksOf(source.keys, keys)
  const published = Object.entries(source.keys)
    .filter(([, spec]) => spec.unpublished !== true)
    .map(([name]) => lockOf(name).record)
  const { descriptions: said } = source
  const wire = { suite: suite.suite, floor: suite.floor }
  return {
    'signing/two-locks/cases.json': {
      description: said.two_locks,
      keys: published,
      cases: source.two_locks.map((one) => twoLockCase(one, lockOf)),
      requests: source.requests.map((one) => requestCase(one, lockOf)),
    },
    'signed-request/cases.json': {
      description: said.signed_request,
      ...wire,
      keys: published.filter((record) => record.generation === 'r1'),
      cases: source.signed_request.map((one) => signedRequestCase(one, lockOf)),
    },
    'signing/enrol/cases.json': {
      description: said.enrol,
      ...wire,
      mac: suite.mac,
      cases: source.enrol.map((one) => enrolCase(one, lockOf)),
    },
  }
}
