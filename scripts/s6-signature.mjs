#!/usr/bin/env node
// S6: one DSSE signature made with a platform key (Secure Enclave on a Mac, Windows Hello on a Windows PC, a hardware
// key on Linux), verified in TypeScript and Go. A person runs the steps; nothing here holds or reads a private key.
//
//   node scripts/s6-signature.mjs pae --platform mac [--dir s6]
//     writes <dir>/mac.pae.bin, the exact PAE bytes to sign with the platform key (SHA-256, the key's own scheme).
//   node scripts/s6-signature.mjs sign --platform mac --helper <presence helper> [--dir s6]
//     asks the presence helper for its key and one signature, and writes the same two files as assemble. On a Mac and on
//     Linux this one step is all, as the helpers sign no bytes outside their own protocol.
//   node scripts/s6-signature.mjs assemble --platform mac --sig mac.sig --public-key mac.pem --scheme <scheme> [--dir s6]
//     writes <dir>/mac.envelope.json and <dir>/mac.key.json from the raw signature and the PKIX public key PEM.
//   node scripts/s6-signature.mjs verify --platform mac [--dir s6]
//     verifies <dir>/mac.envelope.json under <dir>/mac.key.json in TypeScript, then in Go (TestS6Signature).
//
// The signing-s6 workflow runs verify for each platform on its own runner when a person dispatches it.
import { Buffer } from 'node:buffer'
import { execFileSync } from 'node:child_process'
import console from 'node:console'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { signedByHelper } from './presence/sign.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
export const PLATFORMS = ['mac', 'windows', 'linux']
export const SCHEMES = ['ecdsa-p256-sha256', 'rsa-pkcs1v15-sha256', 'rsa-pss-sha256']
export const PAYLOAD_TYPE = 'application/vnd.baori.receipt.v1+json'

/** The fixed payload each platform signs: exact bytes, so every platform signs the same document. */
export const payloadFor = (platform) =>
  Buffer.from(JSON.stringify({ s6: 'platform-key-signature', platform }))

/** The DSSE v1 pre-authentication encoding of the payload. */
export const paeOf = (payloadType, payload) =>
  Buffer.concat([
    Buffer.from(
      `DSSEv1 ${Buffer.byteLength(payloadType)} ${payloadType} ${payload.length} `,
      'utf8',
    ),
    payload,
  ])

/** The envelope for a raw signature made over paeOf(PAYLOAD_TYPE, payloadFor(platform)). */
export const envelopeFor = (platform, keyid, sig) => ({
  payloadType: PAYLOAD_TYPE,
  payload: payloadFor(platform).toString('base64'),
  signatures: [{ keyid, sig: Buffer.from(sig).toString('base64') }],
})

const parseArgs = (argv) => {
  const [command, ...rest] = argv
  const options = { command, dir: 's6' }
  for (let i = 0; i < rest.length; i += 2) {
    const name = rest[i]?.replace(/^--/, '')
    if (name === undefined || rest[i + 1] === undefined) {
      throw new Error(`the option ${rest[i] ?? ''} has no value: pass --<name> <value>.`)
    }
    options[name.replace(/-([a-z])/g, (_, c) => c.toUpperCase())] = rest[i + 1]
  }
  if (!PLATFORMS.includes(options.platform)) {
    throw new Error(`name the platform with --platform ${PLATFORMS.join('|')}.`)
  }
  return options
}

const pathsOf = ({ dir, platform }) => ({
  pae: join(dir, `${platform}.pae.bin`),
  envelope: join(dir, `${platform}.envelope.json`),
  key: join(dir, `${platform}.key.json`),
})

const writePae = (options) => {
  const { pae } = pathsOf(options)
  mkdirSync(options.dir, { recursive: true })
  writeFileSync(pae, paeOf(PAYLOAD_TYPE, payloadFor(options.platform)))
  return `Sign ${pae} with the ${options.platform} platform key over SHA-256, then run assemble.`
}

const assemble = (options) => {
  if (!SCHEMES.includes(options.scheme)) {
    throw new Error(`name the scheme the key declares with --scheme ${SCHEMES.join('|')}.`)
  }
  if (options.sig === undefined || options.publicKey === undefined) {
    throw new Error('pass --sig <raw signature file> and --public-key <PKIX public key PEM file>.')
  }
  const publicKey = readFileSync(options.publicKey, 'utf8')
  return keep(options, { sig: readFileSync(options.sig), scheme: options.scheme, publicKey })
}

const keep = (options, { sig, scheme, publicKey }) => {
  const paths = pathsOf(options)
  const keyid = `s6-${options.platform}`
  mkdirSync(options.dir, { recursive: true })
  const envelope = envelopeFor(options.platform, keyid, sig)
  writeFileSync(paths.envelope, `${JSON.stringify(envelope)}\n`)
  writeFileSync(paths.key, `${JSON.stringify({ keyid, scheme, public_key: publicKey })}\n`)
  return `Wrote ${paths.envelope} and ${paths.key}; commit them and run the signing-s6 workflow.`
}

const sign = (options) => {
  if (options.helper === undefined)
    throw new Error('pass --helper <the installed presence helper>.')
  const pae = paeOf(PAYLOAD_TYPE, payloadFor(options.platform))
  return keep(options, signedByHelper(options.helper, PAYLOAD_TYPE, pae))
}

const verifyInTypeScript = async (paths) => {
  const signing = await import(
    pathToFileURL(join(root, 'packages/contract/dist/signing/index.js')).href
  )
  const entry = JSON.parse(readFileSync(paths.key, 'utf8'))
  const result = await signing.verifyEnvelope(readFileSync(paths.envelope), {
    payloadType: PAYLOAD_TYPE,
    keys: [{ keyid: entry.keyid, scheme: entry.scheme, publicKeyPem: entry.public_key }],
  })
  if (!result.ok) {
    throw new Error(
      `TypeScript refused the S6 signature with ${result.refusal.code}: ${result.refusal.sentence}`,
    )
  }
}

const verifyInGo = (paths) => {
  execFileSync('go', ['test', './internal/dsse/', '-run', '^TestS6Signature$', '-count=1', '-v'], {
    cwd: join(root, 'runtime'),
    stdio: 'inherit',
    env: {
      ...process.env,
      S6_ENVELOPE: resolve(paths.envelope),
      S6_KEY: resolve(paths.key),
      S6_PAYLOAD_TYPE: PAYLOAD_TYPE,
    },
  })
}

const verify = async (options) => {
  const paths = pathsOf(options)
  await verifyInTypeScript(paths)
  verifyInGo(paths)
  return `The ${options.platform} signature verifies in TypeScript and Go.`
}

export const run = async (argv) => {
  const options = parseArgs(argv)
  switch (options.command) {
    case 'pae':
      return writePae(options)
    case 'sign':
      return sign(options)
    case 'assemble':
      return assemble(options)
    case 'verify':
      return verify(options)
    default:
      throw new Error('name a step: pae, sign, assemble or verify.')
  }
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  run(process.argv.slice(2)).then(
    (said) => console.log(said),
    (error) => {
      console.error(`s6-signature: ${error.message}`)
      process.exit(1)
    },
  )
}
