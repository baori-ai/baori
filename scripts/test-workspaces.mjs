#!/usr/bin/env node
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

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

const failed = chosen.filter(
  (workspace) =>
    spawnSync('npm', ['test', '--workspace', workspace, '--if-present'], {
      cwd: root,
      stdio: 'inherit',
    }).status !== 0,
)
if (failed.length > 0) process.stderr.write(`Failed: ${failed.join(', ')}\n`)
process.exit(failed.length === 0 ? 0 : 1)
