#!/usr/bin/env node
// Validates the two plugin copies scripts/plugin-build.mjs built: claude plugin validate and the files the manifest
// names for Claude Code, the shape of Paqad's published plugin for Codex, and no guard or deploy program in either.
//
//   node scripts/plugin-validate.mjs <folder plugin-build wrote>
import { resolve } from 'node:path'
import process from 'node:process'

import { pluginProblems } from '../plugins/build/validate.mjs'

const [folder] = process.argv.slice(2)
if (folder === undefined) {
  process.stderr.write('Give the folder scripts/plugin-build.mjs built into.\n')
  process.exitCode = 1
} else {
  const problems = pluginProblems(resolve(folder))
  process.exitCode = problems.length === 0 ? 0 : 1
  if (problems.length === 0) process.stdout.write('Both plugin copies are valid.\n')
  else process.stderr.write(`The plugins are not valid:\n- ${problems.join('\n- ')}\n`)
}
