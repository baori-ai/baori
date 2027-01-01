// Local bare repositories that stand in for the ones on GitHub. Nothing here reaches the network.
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

const env = {
  ...process.env,
  GIT_CONFIG_GLOBAL: '/dev/null',
  GIT_AUTHOR_NAME: 'someone',
  GIT_AUTHOR_EMAIL: 'someone@example.test',
  GIT_COMMITTER_NAME: 'someone',
  GIT_COMMITTER_EMAIL: 'someone@example.test',
}

export const gitIn = (cwd: string, ...args: string[]): string =>
  execFileSync('git', args, { cwd, env, encoding: 'utf8', stdio: 'pipe' }).trim()

export type Files = Readonly<Record<string, string>>

/** A folder with these files. */
export function folderOf(scratch: string, files: Files): string {
  const folder = mkdtempSync(join(scratch, 'tree-'))
  for (const [name, text] of Object.entries(files)) {
    mkdirSync(dirname(join(folder, name)), { recursive: true })
    writeFileSync(join(folder, name), text)
  }
  return folder
}

/** A bare repository with one commit per step on main, each with its tag, or an empty one. */
export function bareRepository(
  scratch: string,
  steps: readonly { files: Files; tag?: string }[] = [],
): string {
  const bare = join(mkdtempSync(join(scratch, 'bare-')), 'repository.git')
  gitIn(scratch, 'init', '--quiet', '--bare', '--initial-branch=main', bare)
  for (const { files, tag } of steps) {
    const work = mkdtempSync(join(scratch, 'work-'))
    gitIn(work, 'clone', '--quiet', bare, '.')
    gitIn(work, 'checkout', '--quiet', '-B', 'main')
    for (const [name, text] of Object.entries(files)) {
      mkdirSync(dirname(join(work, name)), { recursive: true })
      writeFileSync(join(work, name), text)
    }
    gitIn(work, 'add', '--all')
    gitIn(work, 'commit', '--quiet', '--allow-empty', '-m', tag ?? 'a change')
    if (tag !== undefined) gitIn(work, 'tag', tag)
    gitIn(work, 'push', '--quiet', 'origin', 'main', '--tags')
  }
  return bare
}
