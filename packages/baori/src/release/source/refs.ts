/** The branch and the tags a checkout stands on, read by the local git binary and never from the network. */
import { gitOutput } from './git.js'

/** What the environment of a release is read from. */
export interface Refs {
  /** The checked out branch, or undefined when the checkout is on none. */
  readonly branch: () => string | undefined
  /** The tags on the checked out commit. */
  readonly tags: () => readonly string[]
  /** Every branch this clone knows, its own and those of origin, each once. */
  readonly branches: () => readonly string[]
}

const lines = (said: string | undefined): string[] =>
  (said ?? '').split('\n').filter((line) => line !== '')

const LOCAL = 'refs/heads/'
const ORIGIN = 'refs/remotes/origin/'

/** The refs of a project folder. */
export function refsAt(root: string): Refs {
  return {
    branch: () => lines(gitOutput(root, ['symbolic-ref', '--quiet', '--short', 'HEAD']))[0],
    tags: () => lines(gitOutput(root, ['tag', '--points-at', 'HEAD'])),
    branches: () => {
      const said = gitOutput(root, ['for-each-ref', '--format=%(refname)', LOCAL, ORIGIN])
      const names = lines(said).map((ref) =>
        ref.startsWith(LOCAL) ? ref.slice(LOCAL.length) : ref.slice(ORIGIN.length),
      )
      return [...new Set(names.filter((name) => name !== 'HEAD'))].sort()
    },
  }
}
