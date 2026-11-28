import { existsSync } from 'node:fs'
import { join } from 'node:path'

import type { SetAsideReader } from '../seams/ai-first.js'
import { type RunGit, runGit } from './git.js'

/** The marker baori leave commits in the app folder, the folder holding baori.config.ts (I31). */
export const SET_ASIDE_FILE = '.baori/set-aside'

/**
 * Reads whether Baori is set aside: true only when the marker is on disk and committed in HEAD. An
 * uncommitted or ignored copy, a project outside git and a removed marker all read false (AF-D144).
 */
export function setAsideReader(git: RunGit = runGit): SetAsideReader {
  return {
    isSetAside: (root) =>
      Promise.resolve().then(() => {
        if (!existsSync(join(root, SET_ASIDE_FILE))) return false
        const listed = git(root, ['ls-tree', '--name-only', 'HEAD', '--', SET_ASIDE_FILE])
        return listed.status === 0 && listed.stdout.trim() !== ''
      }),
  }
}
