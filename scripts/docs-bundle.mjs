#!/usr/bin/env node
// docs-bundle.mjs builds the signed offline docs bundle that docs search reads (I10, AF-D101 item 7).
//
//   node scripts/docs-bundle.mjs --pages <folder of .md files> --serial <n> --days <n> \
//     --key <Ed25519 private key PEM outside the repository> [--out <file>]
//
// The serial must rise with every bundle: docs search refuses a bundle with a lower serial than the one installed.
// The private key is read from outside the repository and is refused inside it; the script never prints it. The
// bundle is written to packages/mcp/src/docs/docs-bundle.json unless --out names another file.
import { Buffer } from 'node:buffer'
import { createPrivateKey, sign } from 'node:crypto'
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { dirname, isAbsolute, join, relative, resolve } from 'node:path'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'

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

/** The signed envelope for a folder of pages, a serial, a lifetime and an Ed25519 private key. */
export const buildBundle = ({ pages, serial, days, keyPem, now = new Date() }) => {
  const key = createPrivateKey(keyPem)
  if (key.asymmetricKeyType !== 'ed25519') refuse('The docs key must be an Ed25519 private key.')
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
  const signature = sign(null, pae(DOCS_PAYLOAD_TYPE, body), key)
  return {
    payloadType: DOCS_PAYLOAD_TYPE,
    payload: body.toString('base64'),
    signature: signature.toString('base64'),
  }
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

/** Runs the script with its arguments and gives the file it wrote. */
export const main = (args) => {
  const flags = flagsOf(args)
  if (flags.pages === undefined || flags.key === undefined)
    refuse('Give --pages, --serial, --days and --key.')
  if (insideRepo(flags.key))
    refuse('The docs signing key is inside the repository. Move it outside, then run again.')
  const envelope = buildBundle({
    pages: flags.pages,
    serial: wholeNumber(flags.serial, 'serial'),
    days: wholeNumber(flags.days, 'days'),
    keyPem: readFileSync(flags.key, 'utf8'),
  })
  const out = flags.out ?? defaultOut
  writeFileSync(out, `${JSON.stringify(envelope)}\n`)
  return out
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  try {
    process.stdout.write(`Wrote the docs bundle to ${main(process.argv.slice(2))}.\n`)
  } catch (error) {
    const message =
      error instanceof BundleError
        ? error.message
        : 'The docs bundle was not built. Check the --pages folder and the --key file, then run again.'
    process.stderr.write(`${message}\n`)
    process.exitCode = 1
  }
}
