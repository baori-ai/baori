#!/usr/bin/env node
// Points Baori's own entry of the marketplace at a release, for Claude Code and for Codex. No other entry changes.
//
//   node scripts/marketplace-entry.mjs --version <version> [--dry-run]
//
// BAORI_MARKETPLACE_TOKEN holds the token that may write to the marketplace. A dry run needs no token.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { parseArgs } from 'node:util'

import { pushFiles } from './publish/file.mjs'
import {
  releasedVersion,
  remoteOf,
  repositories,
  ROOT,
  runCommand,
  tokenOf,
} from './publish/git.mjs'
import { marketplaceEdit } from './publish/marketplace.mjs'

runCommand((args) => {
  const { values } = parseArgs({
    args,
    options: { version: { type: 'string' }, 'dry-run': { type: 'boolean', default: false } },
  })
  const dryRun = values['dry-run']
  const version = releasedVersion(values.version)
  const token = tokenOf('BAORI_MARKETPLACE_TOKEN', { dryRun })
  const { name } = JSON.parse(readFileSync(join(ROOT, 'plugins/baori/plugin.json'), 'utf8'))
  const edit = marketplaceEdit({ name, version, repositories: repositories() })
  const remote = remoteOf(repositories().marketplace)
  const did = pushFiles({ remote, message: `baori v${version}`, token, dryRun, edit })
  return `${repositories().marketplace}: ${did} v${version}.`
})
