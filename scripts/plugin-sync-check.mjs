#!/usr/bin/env node
// Fails when a plugin repository is behind the released baori: its main has to be the tag v<version>.
//
//   node scripts/plugin-sync-check.mjs [--version <version>]
//
// With no version it asks npm which baori is the latest. It only reads public repositories and needs no token.
import { execFileSync } from 'node:child_process'
import { parseArgs } from 'node:util'

import {
  PublishRefusal,
  releasedVersion,
  remoteOf,
  repositories,
  runCommand,
} from './publish/git.mjs'
import { syncProblem } from './publish/plugin.mjs'

const latest = () => execFileSync('npm', ['view', 'baori', 'version'], { encoding: 'utf8' }).trim()

runCommand((args) => {
  const { values } = parseArgs({ args, options: { version: { type: 'string' } } })
  const version = releasedVersion(values.version ?? latest())
  const all = repositories()
  const problems = [all['claude-code'], all.codex].flatMap((repository) => {
    const problem = syncProblem({ remote: remoteOf(repository), version })
    return problem === undefined ? [] : [`${repository}: ${problem}`]
  })
  if (problems.length > 0)
    throw new PublishRefusal(
      `${problems.join('; ')}. Run: gh workflow run plugin-publish.yml --repo baori-ai/baori --ref v${version} -f dry_run=false`,
    )
  return `Both plugin repositories are at v${version}.`
})
