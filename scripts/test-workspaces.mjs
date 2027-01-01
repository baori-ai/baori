#!/usr/bin/env node
// Runs the workspace suites in three parts: framework, view and the rest. With BAORI_SHARD=i/n the framework or the
// view runs its slice of the test files with no floor and hands its raw coverage on in dist/coverage, where
// scripts/coverage-merge.mjs judges the floor once for all slices. Unset, a part runs whole and judges its own floor.
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import process from 'node:process'

import { shardOf, sliceOf, weightsOf } from './checks/shard.mjs'
import { readRaw, writeSlice } from './coverage/raw.mjs'
import { runFiles, SUITES, testFiles } from './coverage/suite.mjs'

const root = join(import.meta.dirname, '..')

const all = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')).workspaces
const owned = Object.values(SUITES)
const part = process.argv[2] ?? ''
const chosen = part === 'rest' ? all.filter((one) => !owned.includes(one)) : [SUITES[part]]

if (chosen.includes(undefined)) {
  process.stderr.write(`Name a part to test: framework, view or rest, not "${part}".\n`)
  process.exit(2)
}

/** Runs one slice of a suite, then keeps its coverage, also after a failed test, which has already made the run red. */
const runSlice = (shard) => {
  const workspace = join(root, SUITES[part])
  const raw = mkdtempSync(join(tmpdir(), 'baori-raw-coverage-'))
  const kept = join(root, 'dist/coverage', `${part}-${String(shard.index)}`)
  rmSync(kept, { recursive: true, force: true })
  try {
    const status = runFiles(workspace, sliceOf(testFiles(workspace), shard, weightsOf(part)), raw)
    const { files, broken } = readRaw(raw, workspace)
    if (broken.length > 0) process.stderr.write(`Left out, half written: ${broken.join(', ')}\n`)
    writeSlice(kept, shard, files)
    return status
  } finally {
    rmSync(raw, { recursive: true, force: true })
  }
}

const shard = part === 'rest' ? undefined : shardOf()
delete process.env.BAORI_SHARD
if (shard !== undefined) process.exit(runSlice(shard))

const failed = chosen.filter(
  (workspace) =>
    spawnSync('npm', ['test', '--workspace', workspace, '--if-present'], {
      cwd: root,
      stdio: 'inherit',
    }).status !== 0,
)
if (failed.length > 0) process.stderr.write(`Failed: ${failed.join(', ')}\n`)
process.exit(failed.length === 0 ? 0 : 1)
