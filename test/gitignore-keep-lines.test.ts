import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')

/** A scratch git repository in the OS temp folder holding only the root .gitignore. */
const scratchRepo = (): string => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-keep-lines-'))
  copyFileSync(join(root, '.gitignore'), join(dir, '.gitignore'))
  git(dir, 'init', '--quiet')
  return dir
}

const git = (dir: string, ...args: string[]): string =>
  execFileSync('git', ['-c', 'core.excludesFile=', ...args], {
    cwd: dir,
    encoding: 'utf8',
    env: { PATH: process.env.PATH ?? '', HOME: dir, GIT_CONFIG_NOSYSTEM: '1' },
  })

const touch = (dir: string, path: string): void => {
  mkdirSync(dirname(join(dir, path)), { recursive: true })
  writeFileSync(join(dir, path), 'x\n')
}

/** The paths git would add, with untracked folders listed file by file. */
const addable = (dir: string): string[] =>
  git(dir, 'status', '--porcelain', '--untracked-files=all')
    .split('\n')
    .filter((line) => line !== '')
    .map((line) => line.slice(3))
    .filter((path) => path !== '.gitignore')
    .sort()

const appFiles = [
  'set-aside',
  'config/environments.json',
  'config/keep-awake.json',
  'config.d.ts',
  'cases/C-01M89HTRXP29V1Q0SWGP814FR5.yaml',
  'receipts/session-1.json',
  'ship/1/release.json',
  'state.json',
  'heartbeat.json',
  'run-logs/run-1.jsonl',
]

// @obligation AC-7
void test('AC-7: with the root keep lines exactly .baori/set-aside and .baori/config/ are tracked, the rest stays ignored', () => {
  const dir = scratchRepo()
  try {
    for (const app of ['', 'agents/']) {
      for (const file of appFiles) touch(dir, `${app}.baori/${file}`)
    }
    assert.deepEqual(addable(dir), [
      '.baori/config/environments.json',
      '.baori/config/keep-awake.json',
      '.baori/set-aside',
      'agents/.baori/config/environments.json',
      'agents/.baori/config/keep-awake.json',
      'agents/.baori/set-aside',
    ])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

// @obligation AC-8
void test('AC-8: the root .gitignore ignores an examples/tmp-x folder and everything in it', () => {
  const dir = scratchRepo()
  try {
    touch(dir, 'examples/tmp-x/package.json')
    touch(dir, 'examples/tmp-x/.baori/set-aside')
    touch(dir, 'examples/acme-shop/package.json')
    assert.deepEqual(addable(dir), ['examples/acme-shop/package.json'])
    assert.equal(git(dir, 'check-ignore', 'examples/tmp-x').trim(), 'examples/tmp-x')
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})
