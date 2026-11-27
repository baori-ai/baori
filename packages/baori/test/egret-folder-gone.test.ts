import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { Readable } from 'node:stream'
import { test } from 'node:test'

import { main, type CliSeams } from '../src/cli/main.js'
import { egretLinked, egretLink, readEgretFile } from '../src/egret-folder/read.js'

const mainText = readFileSync(join(import.meta.dirname, '..', 'src', 'cli', 'main.ts'), 'utf8')

/** Every command name of the table in main.ts, so a new command is covered with no edit here. */
const table = mainText.slice(
  mainText.indexOf('new Map<string, Handler>(['),
  mainText.indexOf('\n])'),
)
const commandNames = [...table.matchAll(/^ {2}\[\s*'([^']+)'/gmu)].flatMap((m) =>
  m[1] === undefined ? [] : [m[1]],
)

// dev serves until stopped and never reads .egret, so it cannot finish on its own.
const longRunning = new Set(['dev'])

const git = (cwd: string, ...args: string[]): void => {
  const ran = spawnSync('git', ['-C', cwd, ...args], { encoding: 'utf8' })
  assert.equal(ran.status, 0, ran.stderr)
}

/** A git project with a committed .egret/link.json and an ignored .egret/cache.json. */
const linkedProject = (): string => {
  const root = mkdtempSync(join(tmpdir(), 'egret-gone-'))
  git(root, 'init', '-q')
  mkdirSync(join(root, '.egret'))
  writeFileSync(join(root, '.egret', 'link.json'), '{"company":"c"}')
  writeFileSync(join(root, '.egret', 'cache.json'), '{"linked":true}')
  writeFileSync(join(root, '.gitignore'), '.egret/cache.json\n')
  git(root, 'add', '-A')
  git(root, '-c', 'user.email=t@t', '-c', 'user.name=t', 'commit', '-qm', 'init')
  return root
}

const refuse = (): never => {
  throw new Error('no network in this test')
}

const seams: CliSeams = {
  buildGuard: () => Promise.reject(new Error('no build in this test')),
  fetch: () => Promise.reject(new Error('no network in this test')),
  env: () => undefined,
  stdin: Readable.from([]),
  runDeploy: refuse,
}

void test('EF-20 the command list is read from the table and is not empty', () => {
  assert.ok(commandNames.length >= 25, commandNames.join(','))
  assert.ok(commandNames.includes('deploy'))
})

void test('EF-20 AC-36 every command finishes when .egret disappears between two commands', async () => {
  const root = linkedProject()
  const cwd = process.cwd()
  try {
    rmSync(join(root, '.egret'), { recursive: true, force: true })
    for (const name of commandNames.filter((n) => !longRunning.has(n))) {
      const err: string[] = []
      const out: string[] = []
      const code = await main(
        [name],
        { cwd: root, out: (l) => out.push(l), err: (l) => err.push(l) },
        seams,
      )
      assert.equal(typeof code, 'number', name)
      const said = err.join('\n')
      assert.ok(!/ENOENT|\.egret|at \S+ \(/u.test(said), `${name} said: ${said}`)
    }
  } finally {
    process.chdir(cwd)
    rmSync(root, { recursive: true, force: true })
  }
})

void test('EF-20 a missing folder or file reads as absent and never throws', () => {
  const root = linkedProject()
  try {
    rmSync(join(root, '.egret'), { recursive: true, force: true })
    assert.equal(readEgretFile(root, 'link.json'), undefined)
    assert.equal(egretLink(root), undefined)
    assert.equal(egretLinked(root), false)
    assert.equal(egretLinked(join(root, 'no', 'such', 'folder')), false)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('EF-20 AC-36 only a committed link file makes a project linked, never an ignored cache.json', () => {
  const root = linkedProject()
  try {
    assert.equal(egretLinked(root), true)
    git(root, 'rm', '-q', '--cached', '.egret/link.json')
    assert.equal(egretLinked(root), false, 'an untracked link file does not count')
    rmSync(join(root, '.egret', 'link.json'))
    assert.ok((readEgretFile(root, 'cache.json') ?? '').includes('linked'))
    assert.equal(egretLinked(root), false, 'a leftover cache.json is never linked state')
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('EF-20 a committed link file that is not a JSON object is not linked', () => {
  const root = linkedProject()
  try {
    writeFileSync(join(root, '.egret', 'link.json'), 'not json')
    assert.equal(egretLinked(root), false)
    writeFileSync(join(root, '.egret', 'link.json'), '[1]')
    assert.equal(egretLinked(root), false)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
