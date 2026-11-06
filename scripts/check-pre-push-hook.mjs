#!/usr/bin/env node
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import process from 'node:process'

const LEFTHOOK_CALL = 'call_lefthook run "pre-push" "$@"'
const FIX =
  'Fix: delete those lines from the hook, or run `npx lefthook install --force` to write it again. ' +
  'See docs/instructions/tech-debt/TD-01M6REMJCSJQWJV707ENGW9J4Z.md.'

const hookPath = (root) => {
  const { status, stdout } = spawnSync('git', ['rev-parse', '--git-path', 'hooks/pre-push'], {
    cwd: root,
    encoding: 'utf8',
  })
  return status === 0 ? resolve(root, stdout.trim()) : null
}

const problemIn = (path, text) => {
  const lines = text.split(/\r?\n/)
  const at = lines.lastIndexOf(LEFTHOOK_CALL)
  if (at < 0) {
    return `${path} does not run lefthook, so a failed pre-push job stops nothing. Fix: run \`npx lefthook install\`.`
  }
  const after = lines.slice(at + 1).filter((line) => line.trim() !== '')
  if (after.length === 0) return null
  const shown = after.map((line) => `  ${line}`).join('\n')
  return `${path} holds lines after lefthook's call, and their exit status replaces lefthook's, so a failed pre-push job no longer stops the push:\n${shown}\n${FIX}`
}

const root = resolve(process.argv[2] ?? process.cwd())
const path = hookPath(root)
const problem =
  path !== null && existsSync(path) ? problemIn(path, readFileSync(path, 'utf8')) : null
if (problem !== null) process.stderr.write(`${problem}\n`)
process.exitCode = problem === null ? 0 : 1
