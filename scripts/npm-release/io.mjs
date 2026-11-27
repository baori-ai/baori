// The real git, npm and registry calls behind scripts/npm-release.mjs. The release code takes these as one
// object so the tests can swap in a fake registry. Nothing here reads or writes a token: the registry login is
// the GitHub OIDC trusted publisher, which npm does on its own.
import { execFileSync, spawnSync } from 'node:child_process'
import { join } from 'node:path'

import { check } from '../deploy-pin/check.mjs'

const run = (root, command, args) =>
  execFileSync(command, args, { cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] })

export const realIo = (root) => ({
  pinProblems: () => check(root),
  git: (args) => run(root, 'git', args).trim(),
  tagCommit: (tag) => {
    try {
      return run(root, 'git', ['rev-list', '-n', '1', `refs/tags/${tag}`]).trim()
    } catch {
      return ''
    }
  },
  lockfileCurrent: () =>
    spawnSync('npm', ['ci', '--dry-run', '--ignore-scripts'], { cwd: root, stdio: 'ignore' })
      .status === 0,
  isPublished: (name, version) => {
    const result = spawnSync('npm', ['view', `${name}@${version}`, 'version', '--json'], {
      cwd: root,
      encoding: 'utf8',
    })
    if (result.status === 0) return result.stdout.trim() !== ''
    if (/E404|404 Not Found/.test(`${result.stderr}${result.stdout}`)) return false
    throw new Error(
      `the registry could not say whether ${name}@${version} exists: ${result.stderr.trim().split('\n')[0] ?? 'no answer'}. Run the release again when the registry answers.`,
    )
  },
  dryRun: (dir) => {
    execFileSync('npm', ['publish', '--dry-run', '--ignore-scripts', '--access', 'public'], {
      cwd: join(root, dir),
      stdio: 'inherit',
    })
  },
  publish: (dir) => {
    execFileSync('npm', ['publish', '--provenance', '--access', 'public'], {
      cwd: join(root, dir),
      stdio: 'inherit',
    })
  },
})
