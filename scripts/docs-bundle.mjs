#!/usr/bin/env node
// docs-bundle.mjs builds the signed offline docs bundle that docs search reads (I10, AF-D101 item 7).
//
//   node scripts/docs-bundle.mjs --pages <folder of .md files> --serial <n> --days <n> \
//     --ecdsa-key <P-256 private key PEM> --mldsa-key <ML-DSA-65 private key PEM> \
//     [--generation <name>] [--out <file>] [--records <file>]
//
// The bundle carries both long-lived locks of one docs key generation (FR-11, FR-48): one ECDSA P-256 signature and
// one ML-DSA-65 signature over the same bytes, made through @baori/contract (no cryptography of its own). The serial
// must rise with every bundle: docs search refuses a bundle with a lower serial than the one installed. Both private
// keys are read from outside the repository and are refused inside it; the script never prints them. The bundle is
// written to packages/mcp/src/docs/docs-bundle.json unless --out names another file. --records writes the docs key
// records (public keys only) that docs-key.pub holds. Build packages/contract first (npx tsc -b packages/contract).
import { Buffer } from 'node:buffer'
import { createPrivateKey } from 'node:crypto'
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { dirname, isAbsolute, join, relative, resolve } from 'node:path'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { signLongLived } from '@baori/contract/crypto'
import { keyRecordOf, lockSigningKey } from '@baori/contract/signing'

export const DOCS_PAYLOAD_TYPE = 'application/vnd.baori.docs-bundle.v1+json'
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const defaultOut = join(root, 'packages/mcp/src/docs/docs-bundle.json')
const dayMs = 24 * 60 * 60 * 1000

class BundleError extends Error {}

const refuse = (message) => {
  throw new BundleError(message)
}

/** DSSE pre-authentication encoding, the same bytes packages/mcp/src/docs/bundle.ts verifies. */
const pae = (type, body) =>
  Buffer.concat([Buffer.from(`DSSEv1 ${Buffer.byteLength(type)} ${type} ${body.length} `), body])

const insideRepo = (path) => {
  const rel = relative(root, resolve(path))
  return rel === '' || (!rel.startsWith('..') && !isAbsolute(rel))
}

const markdownFiles = (folder, prefix = '') =>
  readdirSync(join(folder, prefix), { withFileTypes: true }).flatMap((entry) => {
    const rel = prefix === '' ? entry.name : `${prefix}/${entry.name}`
    if (entry.isDirectory()) return markdownFiles(folder, rel)
    return entry.name.endsWith('.md') ? [rel] : []
  })

const pageOf = (folder, rel) => {
  const text = readFileSync(join(folder, rel), 'utf8')
  const heading = /^# (.+)$/mu.exec(text)
  return { id: rel.replace(/\.md$/u, ''), title: heading?.[1] ?? rel, text }
}

const LOCKS = [
  {
    alg: 'ecdsa-p256-sha256',
    flag: 'ecdsa-key',
    fits: (key) => key.asymmetricKeyDetails?.namedCurve === 'prime256v1',
  },
  { alg: 'ml-dsa-65', flag: 'mldsa-key', fits: (key) => key.asymmetricKeyType === 'ml-dsa-65' },
]

/** The private key of one lock, or a refusal naming the flag; the key text is never repeated. */
const lockKey = (lock, pem) => {
  let key
  try {
    key = createPrivateKey(pem)
  } catch {
    refuse(`--${lock.flag} is not a private key in PEM form.`)
  }
  if (!lock.fits(key)) refuse(`--${lock.flag} must be a ${lock.alg} private key.`)
  return key
}

/** The docs key records (public keys only) of the two locks, for docs-key.pub. */
export const docsKeyRecords = ({ keyPems, generation = 'docs-1', now = new Date() }) =>
  LOCKS.map((lock) =>
    keyRecordOf(lock.alg, lockKey(lock, keyPems[lock.alg]), {
      generation,
      validFrom: now.toISOString(),
    }),
  )

/**
 * The signed envelope for a folder of pages, a serial, a lifetime and the two lock private keys of one generation
 * (keyPems maps ecdsa-p256-sha256 and ml-dsa-65 to their PEM text).
 */
export const buildBundle = async ({
  pages,
  serial,
  days,
  keyPems,
  generation = 'docs-1',
  now = new Date(),
}) => {
  const generationKeys = LOCKS.map((lock) =>
    lockSigningKey(lock.alg, lockKey(lock, keyPems[lock.alg]), generation),
  )
  const body = Buffer.from(
    JSON.stringify({
      serial,
      updated_at: now.toISOString(),
      expires_at: new Date(now.getTime() + days * dayMs).toISOString(),
      pages: markdownFiles(pages)
        .sort()
        .map((rel) => pageOf(pages, rel)),
    }),
  )
  const signatures = await signLongLived(generationKeys, pae(DOCS_PAYLOAD_TYPE, body))
  return { payloadType: DOCS_PAYLOAD_TYPE, payload: body.toString('base64'), signatures }
}

const flagsOf = (args) => {
  const flags = {}
  for (let i = 0; i < args.length; i += 2) {
    if (!args[i].startsWith('--') || args[i + 1] === undefined)
      refuse(`Give each flag a value: ${args[i]} has none.`)
    flags[args[i].slice(2)] = args[i + 1]
  }
  return flags
}

const wholeNumber = (value, name) => {
  const number = Number(value)
  if (!Number.isSafeInteger(number) || number < 1)
    refuse(`--${name} must be a whole number above 0.`)
  return number
}

/** The PEM text of each lock's private key, read only from outside the repository. */
const keyPemsOf = (flags) => {
  const keyPems = {}
  for (const lock of LOCKS) {
    const path = flags[lock.flag]
    if (insideRepo(path))
      refuse(
        `The docs signing key --${lock.flag} is inside the repository. Move it outside, then run again.`,
      )
    keyPems[lock.alg] = readFileSync(path, 'utf8')
  }
  return keyPems
}

/** Runs the script with its arguments and gives the file it wrote. */
export const main = async (args) => {
  const flags = flagsOf(args)
  if ([flags.pages, ...LOCKS.map((lock) => flags[lock.flag])].includes(undefined))
    refuse('Give --pages, --serial, --days, --ecdsa-key and --mldsa-key.')
  const keyPems = keyPemsOf(flags)
  const generation = flags.generation ?? 'docs-1'
  const envelope = await buildBundle({
    pages: flags.pages,
    serial: wholeNumber(flags.serial, 'serial'),
    days: wholeNumber(flags.days, 'days'),
    keyPems,
    generation,
  })
  const out = flags.out ?? defaultOut
  writeFileSync(out, `${JSON.stringify(envelope)}\n`)
  if (flags.records !== undefined)
    writeFileSync(
      flags.records,
      `${JSON.stringify(docsKeyRecords({ keyPems, generation }), null, 2)}\n`,
    )
  return out
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  try {
    process.stdout.write(`Wrote the docs bundle to ${await main(process.argv.slice(2))}.\n`)
  } catch (error) {
    const message =
      error instanceof BundleError
        ? error.message
        : 'The docs bundle was not built. Check the --pages folder and the two key files, then run again.'
    process.stderr.write(`${message}\n`)
    process.exitCode = 1
  }
}
