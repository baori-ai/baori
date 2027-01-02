import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, realpathSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'

import { createProject } from '../../src/create/create.js'
import { draft, quietGit, seams } from './create-support.js'

/** The settings a team keeps for its own code at the top of its repository. */
export const teamSettings =
  '{"permissions":{"allow":["Bash(git push:*)"]},"enabledPlugins":{"baori@eliyce":true}}\n'

/** One repository with a Baori app: its top, its app folder and the folder whose settings Baori wrote. */
export interface Repo {
  readonly top: string
  readonly app: string
  readonly right: string
  readonly write: (path: string, text: string) => string
  readonly commit: () => void
  readonly drop: () => void
}

const git = (top: string, ...args: string[]): void => {
  const who = [
    '-c',
    'user.name=t',
    '-c',
    'user.email=t@example.invalid',
    '-c',
    'core.hooksPath=/dev/null',
    ...quietGit,
  ]
  execFileSync('git', ['-C', top, ...who, ...args], { stdio: 'ignore' })
}

/** An empty folder of the OS, by its real path, as a host gives it. */
function folder(): Omit<Repo, 'app' | 'right'> {
  const top = realpathSync(mkdtempSync(join(tmpdir(), 'baori-repo-')))
  return {
    top,
    write: (path, text) => {
      mkdirSync(dirname(join(top, path)), { recursive: true })
      writeFileSync(join(top, path), text)
      return join(top, path)
    },
    commit: () => {
      git(top, 'add', '-A')
      git(top, 'commit', '-qm', 'next')
    },
    drop: () => {
      rmSync(top, { recursive: true, force: true })
    },
  }
}

/** A repository of a team with code and settings of its own, to which baori create then added the app. */
export async function existingRepo(below = ''): Promise<Repo> {
  const made = folder()
  git(made.top, 'init', '-q')
  made.write('.claude/settings.json', teamSettings)
  made.write('src/shop.ts', 'export const word = 1\n')
  made.commit()
  await createProject(join(made.top, below), draft as never, seams())
  const app = join(made.top, below, 'agents')
  return { ...made, app, right: app }
}

/** A new project: baori create ran in an empty repository. */
export async function newProject(): Promise<Repo> {
  const made = folder()
  git(made.top, 'init', '-q')
  await createProject(made.top, draft as never, seams())
  return { ...made, app: join(made.top, 'agents'), right: made.top }
}

/** A project an older baori create made in a repository with a commit: the settings are at its top. */
export async function olderProject(): Promise<Repo> {
  const made = folder()
  git(made.top, 'init', '-q')
  made.write('src/shop.ts', 'export const word = 1\n')
  made.commit()
  await createProject(made.top, draft as never, seams())
  for (const host of ['.claude', '.codex'])
    renameSync(join(made.top, 'agents', host), join(made.top, host))
  return { ...made, app: join(made.top, 'agents'), right: made.top }
}

/** Runs a test on a repository and removes it after. */
export async function withRepo(
  make: () => Promise<Repo>,
  run: (repo: Repo) => Promise<void> | void,
): Promise<void> {
  const repo = await make()
  try {
    await run(repo)
  } finally {
    repo.drop()
  }
}
