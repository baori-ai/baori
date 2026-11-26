import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'

const contractPackage = createRequire(import.meta.url)

export const contractJson = (path: string): unknown =>
  JSON.parse(readFileSync(contractPackage.resolve(`@baori/contract/${path}`), 'utf8')) as unknown

/** Makes the folder a git repository with every file committed, as a made-up author. */
export function commitAll(root: string): void {
  const git = (...args: string[]): void => {
    execFileSync(
      'git',
      [
        '-C',
        root,
        '-c',
        'user.name=Made Up',
        '-c',
        'user.email=made.up@example.test',
        '-c',
        'commit.gpgsign=false',
        '-c',
        'core.hooksPath=/dev/null',
        ...args,
      ],
      { encoding: 'utf8' },
    )
  }
  git('init', '-q')
  git('add', '-A')
  git('commit', '-q', '-m', 'made-up commit')
}
