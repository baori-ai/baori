import { spawnSync } from 'node:child_process'

import { environmentWith } from '../config.js'
import type { CreateSeams } from '../seams/ai-first.js'

/** What one git call gave back. */
interface GitRun {
  readonly status: number | null
  readonly stdout: string
  readonly stderr: string
}

/** Runs git in a folder with no prompt. A test gives its own. */
export type RunGit = (cwd: string, args: readonly string[]) => GitRun

export const runGit: RunGit = (cwd, args) => {
  const ran = spawnSync('git', [...args], {
    cwd,
    encoding: 'utf8',
    env: environmentWith({ GIT_TERMINAL_PROMPT: '0' }),
  })
  return { status: ran.status, stdout: ran.stdout, stderr: ran.stderr }
}

/** A git step that failed, with what git said and the next step. */
export class GitRefusal extends Error {
  override readonly name = 'GitRefusal'
  readonly code = 'git_commit_failed'
  readonly next_step: string

  constructor(what: string, said: string, nextStep: string) {
    super(`${what} Git said: ${said.trim() || 'nothing'}. ${nextStep}`)
    this.next_step = nextStep
  }
}

/** Stages the paths (a removed path too) and commits only them, with the message given. */
export function gitCommitter(git: RunGit = runGit): CreateSeams['git'] {
  return {
    commit: (root, paths, message) =>
      Promise.resolve().then(() => {
        const next = 'Fix what git reports, then run the command again.'
        const added = git(root, ['add', '-A', '--', ...paths])
        if (added.status !== 0)
          throw new GitRefusal(`Git could not stage ${paths.join(', ')}.`, added.stderr, next)
        const committed = git(root, ['commit', '-m', message, '--', ...paths])
        if (committed.status !== 0)
          throw new GitRefusal(`Git could not commit ${paths.join(', ')}.`, committed.stderr, next)
      }),
  }
}
