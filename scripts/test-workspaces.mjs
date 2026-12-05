#!/usr/bin/env node
import { spawnSync } from 'node:child_process'
import { mkdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

import { shardOf } from './checks/shard.mjs'

const root = join(import.meta.dirname, '..')
const OWN = { framework: ['packages/baori'], view: ['packages/view'] }

const all = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')).workspaces
const owned = Object.values(OWN).flat()
const part = process.argv[2] ?? ''
const chosen = part === 'rest' ? all.filter((one) => !owned.includes(one)) : OWN[part]

if (chosen === undefined) {
  process.stderr.write(`Name a part to test: framework, view or rest, not "${part}".\n`)
  process.exit(2)
}

/**
 * One shard of the framework suite: its slice of the test files with coverage written as lcov to coverage/, and no
 * floor, since a slice covers only part of src; scripts/lcov-floor.mjs judges the shards' files together.
 */
const frameworkShard = ({ index, total }) =>
  spawnSync(
    'npx',
    [
      'tsx',
      '--test',
      `--test-shard=${String(index)}/${String(total)}`,
      '--experimental-test-coverage',
      '--test-coverage-include=src/**',
      '--test-reporter=spec',
      '--test-reporter-destination=stdout',
      '--test-reporter=lcov',
      `--test-reporter-destination=${join(root, 'coverage', `framework-${String(index)}.lcov`)}`,
      'test/*.test.ts',
    ],
    { cwd: join(root, 'packages/baori'), stdio: 'inherit' },
  ).status

const shard = part === 'framework' ? shardOf() : undefined
if (shard !== undefined) {
  mkdirSync(join(root, 'coverage'), { recursive: true })
  process.exit(frameworkShard(shard) === 0 ? 0 : 1)
}

const failed = chosen.filter(
  (workspace) =>
    spawnSync('npm', ['test', '--workspace', workspace, '--if-present'], {
      cwd: root,
      stdio: 'inherit',
    }).status !== 0,
)
if (failed.length > 0) process.stderr.write(`Failed: ${failed.join(', ')}\n`)
process.exit(failed.length === 0 ? 0 : 1)
