// An integrator's script: it reads the published v1 schemas and the signing API from the installed @baori/contract
// tarball only, signs a desired state, a release and a trust policy, verifies each and checks it against its schema,
// then gives a wrong key, changed bytes and a JWS. It prints what happened as JSON.
import { Buffer } from 'node:buffer'
import { generateKeyPairSync } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import process from 'node:process'

import { checkRelease, checkTrustPolicy } from '@baori/contract'
import { signEnvelope, verifyEnvelope } from '@baori/contract/signing'
import { Ajv2020 } from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

const require = createRequire(import.meta.url)
const json = (path) => JSON.parse(readFileSync(require.resolve(`@baori/contract/${path}`), 'utf8'))
const text = (path) => readFileSync(require.resolve(`@baori/contract/${path}`), 'utf8')

const ajv = new Ajv2020({ allErrors: true })
;(addFormats.default ?? addFormats)(ajv)
// The contract's own annotation keywords, registered so strict mode still refuses any other.
ajv.addKeyword({ keyword: 'x-baori-contract-version', schemaType: 'string', valid: true })
ajv.addKeyword({ keyword: 'x-open', schemaType: 'boolean', valid: true })
ajv.addKeyword({ keyword: 'x-known-values', schemaType: 'array', valid: true })
ajv.addKeyword({ keyword: 'x-reader-pattern', schemaType: 'string', valid: true })
ajv.addSchema(json('schema/common.json'))
const desiredSchema = ajv.compile(json('schema/protocol/desired-state.json'))

const pair = () => generateKeyPairSync('ec', { namedCurve: 'P-256' })
const ours = pair()
const theirs = pair()
const scheme = 'ecdsa-p256-sha256'
const signer = { keyid: 'integrator', scheme, privateKey: ours.privateKey }
const stranger = { keyid: 'stranger', scheme, privateKey: theirs.privateKey }
const keys = [
  {
    keyid: 'integrator',
    scheme,
    publicKeyPem: ours.publicKey.export({ type: 'spki', format: 'pem' }),
  },
]

const documents = [
  {
    name: 'desired-state',
    payloadType: 'application/vnd.baori.c9.desired-state.v1+json',
    bytes: text('conformance/samples/desired-state.json'),
    valid: (value) => desiredSchema(value) === true,
  },
  {
    name: 'release',
    payloadType: 'application/vnd.baori.release.v1+json',
    bytes: text('conformance/release/pass/first-release.json'),
    valid: (value) => checkRelease(value).ok,
  },
  {
    name: 'trust-policy',
    payloadType: 'application/vnd.baori.trust-policy.v1+json',
    bytes: text('conformance/trust-policy/pass/first-policy.json'),
    valid: (value) => checkTrustPolicy(value).ok,
  },
]

const attempt = async (raw, payloadType) => {
  try {
    const verified = await verifyEnvelope(raw, { payloadType, keys })
    return { threw: false, verified }
  } catch (error) {
    return { threw: true, message: String(error) }
  }
}

const changed = (envelope) => {
  const payload = Buffer.from(envelope.payload, 'base64')
  payload[payload.length - 2] ^= 1
  return JSON.stringify({ ...envelope, payload: payload.toString('base64') })
}

const b64url = (value) => Buffer.from(JSON.stringify(value)).toString('base64url')

const results = []
for (const one of documents) {
  const bytes = Buffer.from(one.bytes)
  const envelope = signEnvelope(one.payloadType, bytes, signer)
  const good = await attempt(JSON.stringify(envelope), one.payloadType)
  results.push({
    name: one.name,
    case: 'good',
    threw: good.threw,
    ok: good.verified?.ok === true,
    valid: good.verified?.ok === true && one.valid(good.verified.payload),
  })
  const bad = {
    'wrong-key': JSON.stringify(signEnvelope(one.payloadType, bytes, stranger)),
    'changed-bytes': changed(envelope),
    'jws-refused': `${b64url({ alg: 'ES256', kid: 'integrator' })}.${b64url(JSON.parse(one.bytes))}.c2ln`,
  }
  for (const [want, raw] of Object.entries(bad)) {
    const got = await attempt(raw, one.payloadType)
    results.push({
      name: one.name,
      case: want,
      threw: got.threw,
      ok: got.verified?.ok === true,
      code: got.verified?.ok === false ? got.verified.refusal.code : undefined,
    })
  }
}
process.stdout.write(JSON.stringify(results))
