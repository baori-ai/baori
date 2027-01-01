#!/usr/bin/env node
// Builds and checks the presence helpers of helpers/presence.
//
//   build mac|linux --out <folder> [--test-build | --version <version>]
//     builds the helper of this machine and prints the sha256 of each file made. On a Mac a version adds the installer.
//   check [--signed] <file>...
//     refuses a test build and, with --signed, a file without its right signature. One refusal is a failure for all.
//   record <released file>...
//     prints packages/baori/presence-helpers.json for a release: the sha256 of the program each system then has.
//   sbom <linux program>
//     prints the CycloneDX list of what is compiled into it.
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

import { checkRelease, checkSigned, installedPrograms } from './presence/check.mjs'
import { buildLinux } from './presence/linux.mjs'
import { buildMac, packMac } from './presence/mac.mjs'
import { sbomOf } from './presence/sbom.mjs'

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..')
const USAGE = [
  'node scripts/presence-helper.mjs',
  'build mac|linux --out <folder> [--test-build | --version <version>],',
  'check [--signed] <file>..., record <file>..., or sbom <program>',
].join(' ')

const say = (text) => process.stdout.write(`${text}\n`)
const wrong = () => new Error(`Run ${USAGE}.`)
const sayDigest = (file) =>
  say(`${createHash('sha256').update(readFileSync(file)).digest('hex')}  ${file}`)

function build([system], { out, version, 'test-build': testBuild }) {
  const builder = { mac: buildMac, linux: buildLinux }[system]
  if (builder === undefined || out === undefined) throw wrong()
  const program = builder({ root: ROOT, out: resolve(out), testBuild })
  sayDigest(program)
  if (system === 'mac' && version !== undefined && !testBuild)
    sayDigest(packMac({ program, out: resolve(out), version }))
}

function check(files, { signed }) {
  if (files.length === 0) throw wrong()
  for (const file of files) {
    checkRelease(file)
    if (signed) checkSigned(file)
  }
  files.forEach(sayDigest)
}

function record(files) {
  if (files.length === 0) throw wrong()
  say(JSON.stringify({ helpers: installedPrograms(files) }, null, 2))
}

function sbom([program]) {
  if (program === undefined) throw wrong()
  say(JSON.stringify(sbomOf(program), null, 2))
}

const { positionals, values } = parseArgs({
  allowPositionals: true,
  options: {
    out: { type: 'string' },
    version: { type: 'string' },
    'test-build': { type: 'boolean', default: false },
    signed: { type: 'boolean', default: false },
  },
})
const [command, ...rest] = positionals

try {
  const step = { build, check, record, sbom }[command]
  if (step === undefined) throw wrong()
  step(rest, values)
} catch (error) {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`)
  process.exitCode = 1
}
