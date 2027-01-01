#!/usr/bin/env node
// Pushes one built plugin copy to the repository of its host, as the commit "baori v<version>" with its tag.
//
//   node scripts/plugin-push.mjs --host claude-code|codex --tree <built copy> --version <version> [--dry-run]
//
// BAORI_PLUGIN_TOKEN holds the token that may write to both plugin repositories. A dry run reads the public repository,
// says what it would do and needs no token.
import { resolve } from 'node:path'
import { parseArgs } from 'node:util'

import {
  PublishRefusal,
  releasedVersion,
  remoteOf,
  repositories,
  runCommand,
  tokenOf,
} from './publish/git.mjs'
import { pushPlugin } from './publish/plugin.mjs'

const HOSTS = ['claude-code', 'codex']

runCommand((args) => {
  const { values } = parseArgs({
    args,
    options: {
      host: { type: 'string' },
      tree: { type: 'string' },
      version: { type: 'string' },
      'dry-run': { type: 'boolean', default: false },
    },
  })
  const { host, tree, 'dry-run': dryRun } = values
  if (!HOSTS.includes(host) || tree === undefined)
    throw new PublishRefusal(`Give --host ${HOSTS.join('|')}, --tree <built copy> and --version.`)
  const version = releasedVersion(values.version)
  const token = tokenOf('BAORI_PLUGIN_TOKEN', { dryRun })
  const repository = repositories()[host]
  const remote = remoteOf(repository)
  const did = pushPlugin({ tree: resolve(tree), remote, version, token, dryRun })
  return `${repository}: ${did} v${version}.`
})
