import { spawnSync } from 'node:child_process'
import {
  chmodSync,
  existsSync,
  mkdirSync,
  readFileSync,
  realpathSync,
  writeFileSync,
} from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'

import type { DraftDescription } from '@baori/contract'

import type { CreatedFile } from './app-files.js'
import { bundleFile } from './bundle-file.js'

/**
 * Paqad's committed files, pre-made at the repository root (AF-D28, AF-D130): the project profile and the
 * configs. Stage models are named by role only (AF-D96) and no hud line is written (AF-D123). Written only when
 * the repository has no .paqad/ yet; an existing one is left as it is, and only a missing bundle file is added
 * (see create.ts). The bundle file comes first, before Paqad's onboarding files.
 */
export function paqadFiles(draft: DraftDescription): readonly CreatedFile[] {
  return [
    bundleFile(),
    {
      path: '.paqad/project-profile.yaml',
      text: [
        'project:',
        `  name: ${draft.name}`,
        `  id: ${draft.name}`,
        `  description: ${JSON.stringify(draft.job)}`,
        'commands:',
        '  install: npm --prefix agents install',
        '  dev: npm --prefix agents run dev',
        '  test: npm --prefix agents test',
        '  build: npm --prefix agents run build',
        '',
      ].join('\n'),
    },
    { path: '.paqad/configs/paqad.yaml', text: 'schema_version: 1\n' },
    {
      path: '.paqad/configs/models.yaml',
      text: [
        'schema_version: 1',
        '# Stage models by role (AF-D96): each host maps a role to its own models.',
        'stage_models:',
        '  planning: strong',
        '  specification: strong',
        '  review: strong',
        '  development: fast',
        '  documentation_sync: cheap',
        '',
      ].join('\n'),
    },
  ]
}

/** The first folder of a path that exists, so git can run there before create has made the folder. */
function existingFolder(path: string): string {
  let folder = resolve(path)
  while (!existsSync(folder) && dirname(folder) !== folder) folder = dirname(folder)
  return folder
}

/** What git says to a question asked in a folder, or undefined when this is not a git repository. */
function gitSays(folder: string, args: readonly string[]): string | undefined {
  const ran = spawnSync('git', [...args], { cwd: existingFolder(folder), encoding: 'utf8' })
  return ran.status === 0 ? ran.stdout.trim() : undefined
}

/** The top of the git repository a folder is in, written the way the folder was, or undefined outside one (A-05). */
export function gitTopOf(folder: string): string | undefined {
  const top = gitSays(folder, ['rev-parse', '--show-toplevel'])
  if (top === undefined || top === '') return undefined
  const near = existingFolder(folder)
  return resolve(near, relative(realpathSync(near), realpathSync(top)))
}

const hookMark =
  '# Baori pre-commit check (written by baori create): a saved case never goes into git.'

/** The hook that refuses a commit holding a saved case, naming each path and the fix (A-10). */
export const preCommitText: string = [
  '#!/bin/sh',
  hookMark,
  "bad=$(git diff --cached --name-only --diff-filter=ACMR | grep -E '(^|/)\\.baori/cases/')",
  'if [ -n "$bad" ]; then',
  '  echo "Baori stopped this commit: a saved case is staged, and a case never goes into git." >&2',
  '  echo "$bad" | while IFS= read -r path; do',
  '    echo "  $path" >&2',
  '    echo "  Take it out of the commit with: git rm --cached $path" >&2',
  '  done',
  '  echo "git commit --no-verify skips this check. Do not use it for a case." >&2',
  '  exit 1',
  'fi',
  '',
].join('\n')

/** What installing the pre-commit hook did. */
export type HookResult = 'written' | 'present' | 'foreign' | 'no-git'

/** Writes the pre-commit hook into the repository's hooks folder; an existing hook that is not Baori's is left alone. */
export function installPreCommit(folder: string): HookResult {
  const hooks = gitSays(folder, ['rev-parse', '--git-path', 'hooks'])
  if (hooks === undefined || hooks === '') return 'no-git'
  const file = join(resolve(existingFolder(folder), hooks), 'pre-commit')
  if (existsSync(file)) return readFileSync(file, 'utf8').includes(hookMark) ? 'present' : 'foreign'
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, preCommitText, { flag: 'wx', mode: 0o755 })
  chmodSync(file, 0o755)
  return 'written'
}
