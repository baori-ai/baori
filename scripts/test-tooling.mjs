#!/usr/bin/env node
import { spawnSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

const TEST_LIMIT_MS = 600_000

const ALONE = [
  'test/guard-load-acceptance.test.ts',
  'test/living-view-acceptance.test.ts',
  'test/rules-runner.test.ts',
]

const root = join(import.meta.dirname, '..')
const files = readdirSync(join(root, 'test'))
  .filter((name) => name.endsWith('.test.ts'))
  .map((name) => `test/${name}`)
  .sort()

const tsx = (args) =>
  spawnSync(
    'npx',
    ['tsx', '--test', `--test-timeout=${TEST_LIMIT_MS}`, '--test-force-exit', ...args],
    { cwd: root, stdio: 'inherit' },
  ).status ?? 1

const together = tsx(files.filter((file) => !ALONE.includes(file)))
const alone = tsx(['--test-concurrency=1', ...ALONE])
process.exit(together === 0 && alone === 0 ? 0 : 1)
