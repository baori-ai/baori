#!/usr/bin/env node
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import process from 'node:process'

const HAND_OVER = 'exec "$(dirname "$0")/lefthook-run" pre-push "$@"'
const SEE = 'See docs/instructions/tech-debt/TD-01M6REMJCSJQWJV707ENGW9J4Z.md.'

const hookPath = (root) => {
  const { status, stdout } = spawnSync('git', ['rev-parse', '--git-path', 'hooks/pre-push'], {
    cwd: root,
    encoding: 'utf8',
  })
  return status === 0 ? resolve(root, stdout.trim()) : null
}

const firstCommand = (text) =>
  text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .find((line) => line !== '' && !line.startsWith('#'))

const problemOf = (root, path) => {
  const tracked = resolve(root, '.githooks/pre-push')
  if (path !== tracked) {
    return `git runs ${path}, not the tracked .githooks/pre-push, so an append there can stop a failed pre-push job from stopping the push. Fix: run \`git config core.hooksPath .githooks\`, which npm install does. ${SEE}`
  }
  if (!existsSync(path)) return `${path} is missing, so git runs no pre-push check. ${SEE}`
  if (firstCommand(readFileSync(path, 'utf8')) !== HAND_OVER) {
    return `${path} does not hand the push to lefthook first with \`${HAND_OVER}\`, so a failed pre-push job may not stop the push. Fix: restore it with \`git checkout -- .githooks/pre-push\`. ${SEE}`
  }
  return null
}

const root = resolve(process.argv[2] ?? process.cwd())
const path = hookPath(root)
const problem = path === null ? null : problemOf(root, path)
if (problem !== null) process.stderr.write(`${problem}\n`)
process.exitCode = problem === null ? 0 : 1
