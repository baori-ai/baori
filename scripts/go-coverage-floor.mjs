#!/usr/bin/env node
import { existsSync, readFileSync } from 'node:fs'
import { join, posix, resolve } from 'node:path'
import process from 'node:process'

const GO_COVERAGE_FLOOR = 95

const MODULE = 'github.com/baori-ai/baori/runtime/'
const GENERATED = /^\/\/ Code generated .* DO NOT EDIT\.$/m
const LEFT_OUT_DIRS = new Set(['examples', 'scripts'])

const sourceOf = (runtime, file) => {
  const path = join(runtime, file.slice(MODULE.length))
  return existsSync(path) ? readFileSync(path, 'utf8') : ''
}

const mainLines = (text) => {
  if (!/^package main$/m.test(text)) return null
  const lines = text.split('\n')
  const start = lines.findIndex((line) => line.startsWith('func main() {'))
  if (start < 0) return null
  const end = lines.findIndex((line, at) => at > start && line === '}')
  return [start + 1, end < 0 ? lines.length : end + 1]
}

const leftOut = ({ runtime, cache }, file, line) => {
  if (!cache.has(file)) {
    const text = sourceOf(runtime, file)
    const generated = GENERATED.test(text.slice(0, text.search(/^package /m)))
    const inDir = file.split('/').some((part) => LEFT_OUT_DIRS.has(part))
    cache.set(file, { whole: generated || inDir, main: mainLines(text) })
  }
  const { whole, main } = cache.get(file)
  return whole || (main !== null && line >= main[0] && line <= main[1])
}

/** Reads a go coverage profile and gives each package's covered and total statements, leaving out RL-0b2d's files. */
function packagesOf(profile, runtime) {
  const blocks = new Map()
  for (const row of profile.split('\n').slice(1)) {
    const match = /^(.+\.go):(\d+)\.\d+,\d+\.\d+ (\d+) (\d+)$/.exec(row.trim())
    if (match === null) continue
    const [, file, line, statements, count] = match
    const key = row.trim().split(' ')[0]
    const held = blocks.get(key)
    const hits = Math.max(Number(count), held?.hits ?? 0)
    blocks.set(key, { file, line: Number(line), statements: Number(statements), hits })
  }
  const cache = new Map()
  const packages = new Map()
  for (const { file, line, statements, hits } of blocks.values()) {
    if (leftOut({ runtime, cache }, file, line)) continue
    const name = posix.dirname(file).replace(MODULE, 'runtime/')
    const totals = packages.get(name) ?? { covered: 0, total: 0 }
    totals.total += statements
    if (hits > 0) totals.covered += statements
    packages.set(name, totals)
  }
  return packages
}

/** Gives one sentence per package below the floor, naming it. */
function belowFloor(packages, floor) {
  const below = []
  for (const [name, { covered, total }] of [...packages].sort(([a], [b]) => a.localeCompare(b))) {
    if (total === 0) continue
    const percent = (covered / total) * 100
    if (percent < floor) {
      below.push(
        `${name} covers ${percent.toFixed(1)}% of its statements, below the ${floor}% floor`,
      )
    }
  }
  return below
}

const main = (args) => {
  const profilePath = resolve(args[0] ?? 'runtime/coverage.out')
  const runtime = resolve(args[1] ?? 'runtime')
  if (!existsSync(profilePath)) {
    process.stderr.write(`No coverage profile at ${profilePath}. Run npm run test:go.\n`)
    return 1
  }
  const packages = packagesOf(readFileSync(profilePath, 'utf8'), runtime)
  const below = belowFloor(packages, GO_COVERAGE_FLOOR)
  for (const sentence of below) process.stderr.write(`${sentence}\n`)
  if (below.length > 0) return 1
  process.stdout.write(
    `Every Go package of ${packages.size} covers at least ${GO_COVERAGE_FLOOR}%.\n`,
  )
  return 0
}

if (import.meta.url === `file://${process.argv[1]}`) process.exitCode = main(process.argv.slice(2))
