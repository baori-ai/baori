#!/usr/bin/env node
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

import { buildMac, packMac } from './presence/mac.mjs'

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..')
const USAGE =
  'node scripts/presence-helper.mjs build mac --out <folder> [--test-build | --version <version>]'

const digestOf = (file) => createHash('sha256').update(readFileSync(file)).digest('hex')

function build(system, { out, version, 'test-build': testBuild }) {
  if (system !== 'mac' || out === undefined) throw new Error(`Run ${USAGE}.`)
  const program = buildMac({ root: ROOT, out: resolve(out), testBuild })
  const made = [program]
  if (version !== undefined && !testBuild)
    made.push(packMac({ program, out: resolve(out), version }))
  for (const file of made) process.stdout.write(`${digestOf(file)}  ${file}\n`)
}

const { positionals, values } = parseArgs({
  allowPositionals: true,
  options: {
    out: { type: 'string' },
    version: { type: 'string' },
    'test-build': { type: 'boolean', default: false },
  },
})
const [command, ...rest] = positionals

try {
  if (command !== 'build') throw new Error(`Run ${USAGE}.`)
  build(rest[0], values)
} catch (error) {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`)
  process.exitCode = 1
}
