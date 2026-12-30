import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import { gitEnvironment, withClone } from './git.mjs'

const MOVED = /\[rejected\]|\[remote rejected\]|fetch first|non-fast-forward/u
const TRIES = 3

function once({ remote, message, token, dryRun, edit }) {
  return withClone(remote, gitEnvironment(token), (folder, run) => {
    const read = (file) => {
      const path = join(folder, file)
      return existsSync(path) ? readFileSync(path, 'utf8') : undefined
    }
    const changed = Object.entries(edit(read)).filter(([file, text]) => read(file) !== text)
    if (changed.length === 0) return 'unchanged'
    if (dryRun) return `would change ${changed.map(([file]) => file).join(' and ')}`
    for (const [file, text] of changed) {
      mkdirSync(dirname(join(folder, file)), { recursive: true })
      writeFileSync(join(folder, file), text)
      run('add', '--', file)
    }
    run('commit', '--quiet', '--message', message)
    run('push', '--quiet', 'origin', 'HEAD:refs/heads/main')
    return 'pushed'
  })
}

/**
 * Changes files of a repository that others write to as well. edit gets a reader and gives the new text of each file
 * by path; nothing else is touched. When somebody pushed in the meantime it reads the files again, at most three times.
 */
export function pushFiles(change) {
  for (let left = TRIES - 1; ; left -= 1) {
    try {
      return once(change)
    } catch (error) {
      if (left === 0 || !MOVED.test(String(error.message))) throw error
    }
  }
}
