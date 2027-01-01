#!/usr/bin/env node
// Makes the Homebrew formula of a released baori from the tarball npm gives, and pushes it to the tap.
//
//   node scripts/homebrew-formula.mjs --version <version> [--dry-run]
//
// BAORI_HOMEBREW_TOKEN holds the token that may write to the tap. A dry run prints the formula and needs no token.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import process from 'node:process'
import { parseArgs } from 'node:util'

import { pushFiles } from './publish/file.mjs'
import { formulaEdit, formulaOf } from './publish/formula.mjs'
import { releasedVersion, remoteOf, repositories, runCommand, tokenOf } from './publish/git.mjs'

const DESCRIPTION = 'Framework for production AI agents'
const npm = (...args) => execFileSync('npm', args, { encoding: 'utf8' }).trim()

function released(version) {
  const folder = mkdtempSync(join(tmpdir(), 'baori-formula-'))
  try {
    const name = `baori@${version}`
    const integrity = npm('view', name, 'dist.integrity')
    npm('pack', name, '--ignore-scripts', '--pack-destination', folder)
    const tarball = join(folder, `baori-${version}.tgz`)
    return formulaOf({ tarball, version, integrity, description: DESCRIPTION })
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}

runCommand((args) => {
  const { values } = parseArgs({
    args,
    options: { version: { type: 'string' }, 'dry-run': { type: 'boolean', default: false } },
  })
  const dryRun = values['dry-run']
  const version = releasedVersion(values.version)
  const token = tokenOf('BAORI_HOMEBREW_TOKEN', { dryRun })
  const text = released(version)
  if (dryRun) process.stdout.write(text)
  const remote = remoteOf(repositories().homebrew)
  const edit = formulaEdit(text, version)
  const did = pushFiles({ remote, message: `baori v${version}`, token, dryRun, edit })
  return `${repositories().homebrew}: ${did} v${version}.`
})
