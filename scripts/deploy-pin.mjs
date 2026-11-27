#!/usr/bin/env node
// deploy-pin.mjs fills and checks the runtime pin that runtime/cmd/deploy embeds. It is the one release step that
// writes runtime-pin.json, run after the images are built and signed; nobody types a pin by hand.
//
//   node scripts/deploy-pin.mjs fill --runtime <repo@sha256:...> --connector <repo@sha256:...>
//     then one of: --key <release private key outside the repository> | --keychain <service>
//                | --runtime-signature <file> --connector-signature <file> [--runtime-payload <file> ...]
//   node scripts/deploy-pin.mjs check [--runtime-digest sha256:... --connector-digest sha256:...]
//   node scripts/deploy-pin.mjs scan
//
// fill verifies each signature against runtime/cmd/deploy/release-key.pub before it writes anything, and writes
// nothing when one fails. check is the pre-publish check: empty pins and keys fail it, so it runs only before npm
// publish. scan is the private key scan alone, run on every push, since the pins stay empty until the owner fills
// them. No verb prints key material. The helpers live in scripts/deploy-pin.
import { Buffer } from 'node:buffer'
import { sign } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { check } from './deploy-pin/check.mjs'
import { scanPrivateKeys } from './deploy-pin/scan.mjs'
import {
  PARTS,
  PIN_FILE,
  PinError,
  RELEASE_KEY_FILE,
  payloadOf,
  privateKeyOf,
  refuse,
  releaseKey,
  splitRef,
  verifies,
} from './deploy-pin/sign.mjs'

export { check, scanPrivateKeys, PinError, PIN_FILE, RELEASE_KEY_FILE }

/** The payload and signature of one image: signed here with the private key, or read from the signed release. */
const signedPart = ({ root, flags, part, image }) => {
  if (flags.key !== undefined || flags.keychain !== undefined) {
    const payload = payloadOf(image.repository, image.digest)
    const der = sign('sha256', payload, { key: privateKeyOf(root, flags), dsaEncoding: 'der' })
    return { payload, signature: Buffer.from(der.toString('base64')) }
  }
  const signatureFile = flags[`${part}-signature`]
  if (signatureFile === undefined)
    refuse(`Give --${part}-signature from the signed release, or --key or --keychain to sign here.`)
  const payloadFile = flags[`${part}-payload`]
  const payload =
    payloadFile === undefined
      ? payloadOf(image.repository, image.digest)
      : readFileSync(payloadFile)
  return { payload, signature: readFileSync(signatureFile) }
}

/** fill writes the pin once every signature verifies against the committed release key, or writes nothing. */
export const fill = (root, flags) => {
  const key = releaseKey(root)
  const pin = {}
  for (const part of PARTS) {
    const image = splitRef(flags[part], part)
    const signed = signedPart({ root, flags, part, image })
    if (!verifies(key, image, signed))
      refuse(
        `The ${part} signature does not verify against ${RELEASE_KEY_FILE}. Nothing was written. ` +
          `Sign the ${part} image with the release key, then fill again.`,
      )
    pin[part] = {
      image: `${image.repository}@${image.digest}`,
      payload: signed.payload.toString('base64'),
      signature: signed.signature.toString('base64'),
    }
  }
  const path = join(root, PIN_FILE)
  writeFileSync(path, `${JSON.stringify(pin, null, 2)}\n`)
  return path
}

const parseFlags = (args) => {
  const flags = {}
  for (let i = 0; i < args.length; i += 2) {
    if (!args[i].startsWith('--') || args[i + 1] === undefined)
      refuse(
        `${args[i]} is not a --flag with a value. Run node scripts/deploy-pin.mjs fill|check --flag value.`,
      )
    flags[args[i].slice(2)] = args[i + 1]
  }
  return flags
}

/** scan fails when a tracked file holds a private key block, and names each one. */
const scanned = (root) => {
  const found = scanPrivateKeys(root)
  for (const file of found)
    process.stderr.write(
      `${file} holds a private key block. Remove it from the repository and keep the key outside it.\n`,
    )
  if (found.length === 0) process.stdout.write('No tracked file holds a private key.\n')
  return found.length === 0 ? 0 : 1
}

const main = (argv) => {
  const [verb, ...rest] = argv
  const flags = parseFlags(rest)
  const root = resolve(flags.root ?? join(dirname(fileURLToPath(import.meta.url)), '..'))
  if (verb === 'fill') {
    process.stdout.write(
      `Wrote ${relative(root, fill(root, flags))} with the runtime and connector pins.\n`,
    )
    return 0
  }
  if (verb === 'scan') return scanned(root)
  if (verb !== 'check') refuse('Run node scripts/deploy-pin.mjs fill, check or scan.')
  const problems = check(root, flags)
  for (const problem of problems)
    process.stderr.write(
      `${problem}. Fill it before publishing to npm (an owner step), then check again.\n`,
    )
  if (problems.length === 0)
    process.stdout.write('The runtime pin and public keys are filled and verify.\n')
  return problems.length === 0 ? 0 : 1
}

if (
  process.argv[1] !== undefined &&
  import.meta.url === pathToFileURL(resolve(process.argv[1])).href
) {
  try {
    process.exitCode = main(process.argv.slice(2))
  } catch (error) {
    if (!(error instanceof PinError)) throw error
    process.stderr.write(`${error.message}\n`)
    process.exitCode = 1
  }
}
