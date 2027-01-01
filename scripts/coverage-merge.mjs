#!/usr/bin/env node
// Judges the coverage floor of a suite once, on the raw coverage of all its slices, with Node's own counting. A slice
// that is missing or incomplete fails the run, as the files its tests cover would read as uncovered or not at all.
//   node scripts/coverage-merge.mjs framework --slices 3 --from dist/coverage
//   node scripts/coverage-merge.mjs --raw <folder> --workspace <folder>   the raw files of one whole run
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import process from 'node:process'
import { parseArgs } from 'node:util'

import { readRaw, readSlice, writeRaw } from './coverage/raw.mjs'
import { judge, SUITES } from './coverage/suite.mjs'

const root = join(import.meta.dirname, '..')

/** The raw files of every slice 1 to total under a folder, or an error that names the slices that are missing. */
export function filesOf(from, suite, total) {
  const slices = Array.from({ length: total }, (_, at) => {
    const slice = readSlice(join(from, `${suite}-${String(at + 1)}`))
    return slice?.index === at + 1 && slice.total === total ? slice : undefined
  })
  const missing = slices.flatMap((slice, at) => (slice === undefined ? [String(at + 1)] : []))
  if (total < 1 || missing.length > 0)
    throw new Error(
      `The coverage of slice ${missing.join(', ')} of ${String(total)} of ${suite} is missing or incomplete, so the floor cannot be judged. Run that slice again.`,
    )
  return slices.flatMap(({ files }) => files)
}

/** Judges the files against the floor in the package's own test script and gives its exit code. */
export function judgeFiles(workspace, files) {
  const raw = mkdtempSync(join(tmpdir(), 'baori-coverage-'))
  try {
    writeRaw(raw, files)
    return judge(workspace, raw)
  } finally {
    rmSync(raw, { recursive: true, force: true })
  }
}

const chosen = () => {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: {
      from: { type: 'string', default: 'dist/coverage' },
      slices: { type: 'string', default: '' },
      raw: { type: 'string' },
      workspace: { type: 'string' },
    },
  })
  if (values.raw !== undefined && values.workspace !== undefined) {
    const workspace = resolve(values.workspace)
    const { files, broken } = readRaw(values.raw, workspace)
    if (broken.length > 0) process.stderr.write(`Left out, half written: ${broken.join(', ')}\n`)
    return { workspace, files }
  }
  const suite = positionals[0] ?? ''
  const total = Number(values.slices)
  if (SUITES[suite] === undefined || !Number.isInteger(total) || total < 1)
    throw new Error('Name a suite, framework or view, and how many --slices it ran in.')
  return { workspace: join(root, SUITES[suite]), files: filesOf(values.from, suite, total) }
}

if (import.meta.url === `file://${process.argv[1]}`) {
  try {
    const { workspace, files } = chosen()
    process.exitCode = judgeFiles(workspace, files)
  } catch (error) {
    process.stderr.write(`${error.message}\n`)
    process.exitCode = 1
  }
}
