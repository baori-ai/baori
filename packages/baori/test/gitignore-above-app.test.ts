import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { ensureIgnored, ignoreLines } from '../src/cli/build/gitignore.js'

const above = [
  '**/.baori/*',
  ...ignoreLines.slice(1).map((line) => `!**/${line.slice(1)}`),
  'storage/',
]

const repoWith = (rootIgnore: readonly string[]): string => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-ignore-above-'))
  execFileSync('git', ['init', '--quiet'], { cwd: dir })
  writeFileSync(join(dir, '.gitignore'), `${rootIgnore.join('\n')}\n`)
  mkdirSync(join(dir, 'agents'))
  return dir
}

void test('a .gitignore above an app under agents/ that ignores and keeps every line gets no second .gitignore', () => {
  const dir = repoWith(above)
  try {
    ensureIgnored(join(dir, 'agents'))
    assert.equal(existsSync(join(dir, 'agents', '.gitignore')), false)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

void test('a .gitignore above that misses a keep line still gets the app its own lines', () => {
  const dir = repoWith(above.filter((line) => !line.includes('erased')))
  try {
    ensureIgnored(join(dir, 'agents'))
    assert.equal(
      readFileSync(join(dir, 'agents', '.gitignore'), 'utf8'),
      `${[...ignoreLines, 'storage/'].join('\n')}\n`,
    )
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

void test('a .gitignore in the app that lists the lines in **/ form is taken as covering them', () => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-ignore-glob-'))
  try {
    const own = [
      '**/.baori/*',
      ...ignoreLines.slice(1).map((line) => `!**/${line.slice(1)}`),
      '**/storage/',
    ].join('\n')
    writeFileSync(join(dir, '.gitignore'), `${own}\n`)
    ensureIgnored(dir)
    assert.equal(readFileSync(join(dir, '.gitignore'), 'utf8'), `${own}\n`)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})
