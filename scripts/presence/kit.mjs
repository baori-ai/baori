import { spawnSync } from 'node:child_process'
import { Buffer } from 'node:buffer'
import { createHash, createPublicKey, verify } from 'node:crypto'
import { performance } from 'node:perf_hooks'

import { checkSignerReply } from '@baori/contract'
import { pae } from '@baori/contract/signing'

const RELEASE = 'application/vnd.baori.release.v1+json'
const POLICY = 'application/vnd.baori.trust-policy.v1+json'
const OTHER_KEY = `sha256:${'0'.repeat(64)}`

/** One run of a helper with the line given: its one reply, checked against the contract, or what was wrong with it. */
export function ask(program, line, env = {}) {
  const from = performance.now()
  const ran = spawnSync(program, [], { input: line, env, encoding: 'utf8', timeout: 60_000 })
  const took = performance.now() - from
  if (ran.error !== undefined) throw new Error(`the helper did not run: ${ran.error.message}`)
  if (ran.status !== 0) throw new Error(`the helper ended with ${String(ran.status ?? ran.signal)}`)
  if (ran.stderr !== '') throw new Error(`the helper wrote to stderr: ${ran.stderr}`)
  if (!/^[^\n]+\n$/u.test(ran.stdout)) throw new Error(`it is not one line: ${ran.stdout}`)
  const checked = checkSignerReply(JSON.parse(ran.stdout))
  if (!checked.ok) throw new Error(`the reply is not in the contract: ${ran.stdout}`)
  return { reply: checked.value, took, output: ran.stdout }
}

/** One request line of the protocol. */
export const lineOf = (request) => `${JSON.stringify({ protocol: 1, ...request })}\n`

/** The line that asks for a signature of a small release, or what a case changes in it. */
export const signLine = (keyId, change = {}) =>
  lineOf({
    op: 'sign',
    key_id: keyId,
    payload_type: RELEASE,
    pae_base64: Buffer.from(pae(RELEASE, Buffer.from('{"release":1}'))).toString('base64'),
    ...change,
  })

const base64 = (type, body = '{}') => Buffer.from(pae(type, Buffer.from(body))).toString('base64')

const brokenPae = (from, to) =>
  Buffer.from(
    Buffer.from(pae(RELEASE, Buffer.from('{}')))
      .toString()
      .replace(from, to),
  ).toString('base64')

/** The lines a helper must refuse before it touches a key, each with the code it answers. */
const refusedLines = (id) => [
  ['no line at all', '', 'bad-request'],
  ['a line that is not JSON', '{not json\n', 'bad-request'],
  ['a line that is no object', '[]\n', 'bad-request'],
  ['two lines', `${signLine(id)}${signLine(id)}`, 'bad-request'],
  ['another protocol', lineOf({ protocol: 2, op: 'public-key' }), 'bad-request'],
  ['a protocol that is a word', lineOf({ protocol: '1', op: 'public-key' }), 'bad-request'],
  ['an operation it does not know', lineOf({ op: 'create' }), 'bad-request'],
  ['a field it does not know', signLine(id, { pin: '123456' }), 'bad-request'],
  ['no key to sign with', signLine(undefined), 'bad-request'],
  ['a key id that is none', signLine('sha256:abc'), 'bad-request'],
  ['bytes for a public key', lineOf({ op: 'public-key', pae_base64: 'AAAA' }), 'bad-request'],
  ['bytes that are not base64', signLine(id, { pae_base64: '****' }), 'bad-request'],
  [
    'another payload type than announced',
    signLine(id, { payload_type: POLICY }),
    'payload-refused',
  ],
  [
    'a payload type nobody knows',
    signLine(id, { payload_type: 'text/plain', pae_base64: base64('text/plain') }),
    'payload-refused',
  ],
  ['bytes that are no signature input', signLine(id, { pae_base64: 'AAAA' }), 'payload-refused'],
  [
    'a body shorter than it says',
    signLine(id, { pae_base64: brokenPae(' 2 {}', ' 3 {}') }),
    'payload-refused',
  ],
  [
    'a body longer than it says',
    signLine(id, { pae_base64: brokenPae(' 2 {}', ' 1 {}') }),
    'payload-refused',
  ],
  [
    'a length with a zero before it',
    signLine(id, { pae_base64: brokenPae(' 2 {}', ' 02 {}') }),
    'payload-refused',
  ],
]

const expectCode = (found, code, what) => {
  if (found.reply.ok || found.reply.code !== code)
    throw new Error(`${what} gave ${found.output.trim()}, want ${code}`)
}

/** The public key a helper gives when it is asked for the one it holds, checked against its own id. */
export function heldKey(program, env) {
  const { reply, output } = ask(program, lineOf({ op: 'public-key' }), env)
  if (!reply.ok || !('public_key_base64' in reply)) throw new Error(`it gave no key: ${output}`)
  const spki = Buffer.from(reply.public_key_base64, 'base64')
  const id = `sha256:${createHash('sha256').update(spki).digest('hex')}`
  if (id !== reply.key_id) throw new Error(`the key id ${reply.key_id} is not the digest ${id}`)
  return {
    id,
    store: reply.store,
    key: createPublicKey({ key: spki, format: 'der', type: 'spki' }),
  }
}

/** Whether a reply holds the DER signature of the release line under a key. */
export function signedBy(reply, key) {
  if (!reply.ok || !('signature_base64' in reply)) return false
  const bytes = pae(RELEASE, Buffer.from('{"release":1}'))
  const signature = Buffer.from(reply.signature_base64, 'base64')
  return signature[0] === 0x30 && verify('sha256', bytes, { key, dsaEncoding: 'der' }, signature)
}

/**
 * The conformance kit of the presence helper protocol. people gives the environment in which the person confirms,
 * cancels, does not answer, or holds no key; the software or token behind the helper is the caller's. It gives the names
 * of the cases that held, and throws at the first that did not.
 */
export function runKit(program, people) {
  const { id, key, store } = heldKey(program, people.confirms)
  const named = ask(program, lineOf({ op: 'public-key', key_id: id }), people.confirms)
  if (!named.reply.ok || named.reply.key_id !== id)
    throw new Error('the key asked by its id is another')
  const signed = ask(program, signLine(id), people.confirms)
  if (!signedBy(signed.reply, key) || signed.reply.key_id !== id)
    throw new Error(`the signature does not verify: ${signed.output}`)
  const cases = [
    ['a cancel', signLine(id), 'cancelled', people.cancels],
    ['nobody answering', signLine(id), 'timed-out', people.waits],
    ['no key, asked for one', lineOf({ op: 'public-key' }), 'no-key', people.empty],
    ['no key, asked to sign', signLine(id), 'no-key', people.empty],
    ['the public key of another key', lineOf({ op: 'public-key', key_id: OTHER_KEY }), 'no-key'],
    ['a signature under another key', signLine(OTHER_KEY), 'no-key'],
    ...refusedLines(id),
  ]
  for (const [what, line, code, env = people.untouched] of cases)
    expectCode(ask(program, line, env), code, what)
  return { store, held: ['a right signature', ...cases.map(([what]) => what)] }
}
