import { Buffer } from 'node:buffer'
import { createPublicKey } from 'node:crypto'

import { ask, lineOf } from './kit.mjs'

const said = (program, request) => {
  const { reply } = ask(program, lineOf(request))
  if (!reply.ok)
    throw new Error(`the presence helper refused with ${reply.code}: ${reply.sentence}`)
  return reply
}

/** One signature by an installed presence helper over exact bytes, with its scheme and the public key as PEM. */
export function signedByHelper(program, payloadType, pae) {
  const held = said(program, { op: 'public-key' })
  const der = Buffer.from(held.public_key_base64, 'base64')
  const signed = said(program, {
    op: 'sign',
    key_id: held.key_id,
    payload_type: payloadType,
    pae_base64: Buffer.from(pae).toString('base64'),
  })
  const key = createPublicKey({ key: der, format: 'der', type: 'spki' })
  return {
    sig: Buffer.from(signed.signature_base64, 'base64'),
    scheme: signed.scheme,
    publicKey: key.export({ format: 'pem', type: 'spki' }),
  }
}
