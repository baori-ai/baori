/**
 * The git seam of baori release: the commit, whether the tree is dirty, the tracked files, the commit authors of the
 * released range and the https address of the origin. The real one runs the local git binary, which reads the folder
 * and never the network; a test gives its own.
 */
import { spawnSync } from 'node:child_process'

import { releaseNoGit } from '../release-errors.js'

/** What baori release reads from git. */
export interface Git {
  /** The commit HEAD names, 40 or 64 hex characters. Refuses release-no-git when there is none. */
  readonly commit: () => string
  /** Whether a tracked file changed or an untracked file is not ignored. */
  readonly dirty: () => boolean
  /** The tracked files, relative to the project folder. */
  readonly files: () => readonly string[]
  /** The author email of each commit after since up to HEAD, or of every commit when since is not given. */
  readonly authors: (since: string | undefined) => readonly string[]
  /** The origin's https address with no user info, or undefined. */
  readonly remote: () => string | undefined
}

/** What a git command says in a folder, or undefined when it fails. */
export const gitOutput = (root: string, args: readonly string[]): string | undefined => {
  const ran = spawnSync('git', ['-C', root, ...args], {
    encoding: 'utf8',
    maxBuffer: 256 * 1024 * 1024,
  })
  return ran.status === 0 ? ran.stdout : undefined
}

const COMMIT = /^[0-9a-f]{40}([0-9a-f]{24})?$/u

const isAncestor = (root: string, commit: string): boolean =>
  COMMIT.test(commit) &&
  gitOutput(root, ['merge-base', '--is-ancestor', commit, 'HEAD']) !== undefined

const safeRemote = (address: string | undefined): string | undefined => {
  const url = address?.trim() ?? ''
  if (!/^https:\/\/[!-~]+$/u.test(url) || url.length > 2048) return undefined
  return new URL(url).username === '' && !url.includes('@') ? url : undefined
}

/** The git of a project folder, read through the local git binary. */
export function gitAt(root: string): Git {
  return {
    commit: () => {
      const commit = gitOutput(root, ['rev-parse', '--verify', 'HEAD^{commit}'])?.trim() ?? ''
      if (!COMMIT.test(commit)) throw releaseNoGit()
      return commit
    },
    dirty: () => (gitOutput(root, ['status', '--porcelain']) ?? 'unknown').trim() !== '',
    files: () =>
      (gitOutput(root, ['ls-files', '-z']) ?? '').split('\0').filter((one) => one !== ''),
    authors: (since) => {
      const range = since !== undefined && isAncestor(root, since) ? [`${since}..HEAD`] : ['HEAD']
      const said = gitOutput(root, ['log', '--format=%ae', ...range]) ?? ''
      return said.split('\n').filter((one) => one !== '')
    },
    remote: () => safeRemote(gitOutput(root, ['config', '--get', 'remote.origin.url'])),
  }
}
