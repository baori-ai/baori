#!/usr/bin/env node
// npm run contract:pack: reproducible tarballs of @baori/contract, @baori/signer, @baori/view and @baori/tokens, the
// sha256 of each beside it, and the pins.json that names each by version and sha256. Before launch (AF-D125) the tag
// is a release candidate contract-v1.0.0-rc.<N> cut from main; after launch it is contract-v<version>. Nothing here
// publishes to a registry.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { Buffer } from 'node:buffer'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { checkOnMain, preLaunchOf, tagFor } from './contract-pack/tag.mjs'
import { tarball } from './contract-pack/tarball.mjs'

export const PACKAGES = ['packages/contract', 'packages/signer', 'packages/view', 'packages/tokens']
export const DEFAULT_OUT = 'dist/contract-pack'

export const sha256 = (bytes) => createHash('sha256').update(bytes).digest('hex')

const git = (root, args) => {
  try {
    return execFileSync('git', ['-C', root, ...args], {
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim()
  } catch {
    return ''
  }
}

/** Refuses to pack a version whose tag already exists at another commit, or over changed sources. */
export const checkTag = (root, tag) => {
  const tagged = git(root, ['rev-list', '-n', '1', `refs/tags/${tag}`])
  if (tagged === '') return
  if (tagged !== git(root, ['rev-parse', 'HEAD'])) {
    throw new Error(
      `${tag} already exists at another commit: refusing to overwrite, bump the version`,
    )
  }
  if (git(root, ['status', '--porcelain', '--', ...PACKAGES]) !== '') {
    throw new Error(`${tag} already exists and the packages changed since: refusing to overwrite`)
  }
}

/** Builds every tarball in memory and the pins that name them. */
export const build = (root, wanted) => {
  const version = JSON.parse(readFileSync(join(root, PACKAGES[0], 'package.json'), 'utf8')).version
  const tag = tagFor({ version, wanted, preLaunch: preLaunchOf(root) })
  const built = PACKAGES.map((dir) => {
    if (!existsSync(join(root, dir, 'package.json'))) {
      throw new Error(`${dir} is missing: every tag ships its tarball`)
    }
    const manifest = JSON.parse(readFileSync(join(root, dir, 'package.json'), 'utf8'))
    const bytes = tarball(join(root, dir))
    const file = `${manifest.name.replace(/^@/, '').replace('/', '-')}-${manifest.version}.tgz`
    return { name: manifest.name, version: manifest.version, file, bytes, sha256: sha256(bytes) }
  })
  const packages = Object.fromEntries(
    built.map(({ name, version: v, file, sha256: sum }) => [
      name,
      { version: v, file, sha256: sum },
    ]),
  )
  return { tag, built, pins: { version, tag, packages } }
}

/** Refuses a tarball whose sha256 differs from its pin. */
export const verifyPin = (bytes, pin) => {
  const found = sha256(bytes)
  if (found !== pin.sha256) {
    throw new Error(
      `${pin.file}: sha256 ${found} differs from pins.json ${pin.sha256}: refusing it`,
    )
  }
}

const writeOnce = (path, bytes) => {
  if (existsSync(path) && !readFileSync(path).equals(bytes)) {
    throw new Error(`${path} exists with other content: refusing to overwrite`)
  }
  writeFileSync(path, bytes)
}

/** Packs into out: refuses an existing tag at another commit and any file that would change. */
export const pack = ({ root, out, tag: wanted }) => {
  const { tag, built, pins } = build(root, wanted)
  if (preLaunchOf(root)) checkOnMain(root, tag)
  checkTag(root, tag)
  mkdirSync(out, { recursive: true })
  const pinsBytes = Buffer.from(`${JSON.stringify(pins, null, 2)}\n`)
  for (const one of built) {
    writeOnce(join(out, one.file), one.bytes)
    writeOnce(join(out, `${one.file}.sha256`), Buffer.from(`${one.sha256}  ${one.file}\n`))
  }
  writeOnce(join(out, 'pins.json'), pinsBytes)
  return pins
}

/** Builds again and compares with the pins.json already in out. */
export const checkPins = ({ root, out }) => {
  const recorded = JSON.parse(readFileSync(join(out, 'pins.json'), 'utf8'))
  const { built } = build(root, recorded.tag)
  for (const one of built) {
    const pin = recorded.packages[one.name]
    if (pin === undefined) throw new Error(`pins.json has no pin for ${one.name}`)
    verifyPin(one.bytes, pin)
  }
  return recorded
}

const option = (args, name) => {
  const at = args.indexOf(name)
  return at < 0 ? undefined : args[at + 1]
}

const main = (args) => {
  const root = resolve(option(args, '--root') ?? '.')
  const out = resolve(root, option(args, '--out') ?? DEFAULT_OUT)
  const verify = option(args, '--verify')
  if (verify !== undefined) {
    const pins = JSON.parse(readFileSync(option(args, '--pins') ?? join(out, 'pins.json'), 'utf8'))
    const bytes = readFileSync(verify)
    const pin = Object.values(pins.packages).find((one) => verify.endsWith(one.file))
    if (pin === undefined) throw new Error(`pins.json has no pin for ${verify}`)
    verifyPin(bytes, pin)
    return `${pin.file} matches pins.json`
  }
  const pins = args.includes('--check')
    ? checkPins({ root, out })
    : pack({ root, out, tag: option(args, '--tag') })
  return Object.values(pins.packages)
    .map((one) => `${one.file} ${one.sha256}`)
    .join('\n')
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  try {
    process.stdout.write(`${main(process.argv.slice(2))}\n`)
  } catch (error) {
    process.stderr.write(`contract:pack: ${error.message}\n`)
    process.exit(1)
  }
}
