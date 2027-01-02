/** What baori create says at its end: which folder to open, and what its pre-commit check did. */
import type { HookResult } from '../../create/checker-files.js'
import type { Io } from '../io.js'

/** In an existing repository: which folder to open, and what a session at the top does without (issue 195). */
export function openSentences(app: string, io: Io): void {
  io.out(
    `Open ${app} in Claude Code or Codex to work on the agent; the rest of this repository keeps its own settings.`,
  )
  io.out(
    'The sandbox, the git push refusal, the host list and the hidden keys do not apply in a session at the top of this repository.',
  )
}

/** Says what the pre-commit hook did, only when a person has something to do about it. */
export function hookSentence(hook: HookResult | undefined, io: Io): void {
  if (hook === 'foreign')
    io.out(
      'This repository already has a pre-commit hook, so Baori left it alone. Add a check to it that refuses any staged path under .baori/cases/.',
    )
  if (hook === 'no-git')
    io.out(
      'This folder is not a git repository yet, so no pre-commit check was added. Once it is, add a pre-commit check that refuses any staged path under .baori/cases/.',
    )
}
