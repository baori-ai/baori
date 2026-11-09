import assert from 'node:assert/strict'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { BuildError } from '../src/index.js'
import { envListedIn } from '../src/cli/build/env-pattern.js'
import { checkEnvIgnored } from '../src/cli/build/gitignore.js'
import { gitRepo } from './cli-support.js'
import { projectWith } from './config-support.js'

const ignoring = ['.env', '/.env', '**/.env', '*.env', '.env*', '*', '.e?v', '!.env\n.env']
const notIgnoring = ['', '.baori/', '.env/', 'config/.env', '# .env', '.env.local', '.env\n!.env']

for (const text of ignoring) {
  void test(`AC-22: the .gitignore pattern ${JSON.stringify(text)} ignores .env`, () => {
    assert.equal(envListedIn(`node_modules/\n${text}\n`), true)
  })
}

for (const text of notIgnoring) {
  void test(`AC-22: the .gitignore text ${JSON.stringify(text)} leaves .env unignored`, () => {
    assert.equal(envListedIn(text), false)
  })
}

function judged(root: string, gitignore: string): string {
  writeFileSync(join(root, '.env'), 'SHOP_KEY=x\n')
  writeFileSync(join(root, '.gitignore'), gitignore)
  try {
    checkEnvIgnored(root)
  } catch (error) {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, 'env-not-ignored')
    return 'stops'
  }
  return 'passes'
}

const cases: readonly [string, string][] = [
  ['.env\n', 'passes'],
  ['*.env\n', 'passes'],
  ['.baori/\n', 'stops'],
  ['.env\n!.env\n', 'stops'],
]

void test('AC-22: inside a git work tree, git answers whether .env is ignored', () => {
  const project = projectWith({})
  gitRepo(project.root)
  try {
    for (const [gitignore, outcome] of cases) {
      assert.equal(judged(project.root, gitignore), outcome, gitignore)
    }
  } finally {
    project.drop()
  }
})

void test('AC-22: outside a git work tree, the .gitignore patterns answer', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-env-'))
  try {
    for (const [gitignore, outcome] of cases) {
      assert.equal(judged(root, gitignore), outcome, gitignore)
    }
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
