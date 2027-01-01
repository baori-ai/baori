/** baori create in a repository a team already has: what goes where, and what it says (issue 195). */
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { basename, dirname, join } from 'node:path'
import { test } from 'node:test'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { createProject } from '../src/create/create.js'
import { gitRepo, keep } from './cli-support.js'
import { draft, draftFile, listed, scratch, seams, tree } from './create/create-support.js'

const settingsFiles = ['.claude/settings.json', '.codex/config.toml']

/** A repository of a team: one commit, and host settings of its own at the top. */
function existingRepository(root: string): void {
  gitRepo(root)
  mkdirSync(join(root, '.claude'))
  writeFileSync(
    join(root, '.claude', 'settings.json'),
    '{"permissions":{"allow":["Bash(git push:*)"]}}\n',
  )
  writeFileSync(join(root, 'README.md'), 'ours\n')
  const git = (...args: string[]) =>
    execFileSync('git', [
      '-C',
      root,
      '-c',
      'user.name=t',
      '-c',
      'user.email=t@example.invalid',
      ...args,
    ])
  git('add', '.')
  git('commit', '-qm', 'first')
}

/** The files of a folder but git's own. */
const ownFiles = (root: string): Record<string, string> =>
  Object.fromEntries(Object.entries(tree(root)).filter(([path]) => !path.startsWith('.git/')))

void test('AC-77: in a repository with a commit, create adds only .paqad/ and agents/ at the top, both settings files are in agents/ and no file changed', async () => {
  const dir = scratch()
  try {
    existingRepository(dir.root)
    const before = ownFiles(dir.root)
    const top = readdirSync(dir.root)
    await createProject(dir.root, draft as never, seams())
    const added = readdirSync(dir.root).filter((name) => !top.includes(name))
    assert.deepEqual(added.sort(), ['.paqad', 'agents'])
    const after = ownFiles(dir.root)
    for (const file of settingsFiles) assert.ok(`agents/${file}` in after, file)
    for (const [path, text] of Object.entries(before)) assert.equal(after[path], text, path)
  } finally {
    dir.drop()
  }
})

for (const [given, arrange] of [
  ['an empty folder', () => undefined],
  ['a fresh git init with no commit', gitRepo],
] as const)
  void test(`AC-78: in ${given} create writes the same files in the same places as before`, async () => {
    const dir = scratch()
    try {
      arrange(dir.root)
      await createProject(dir.root, draft as never, seams())
      assert.deepEqual(Object.keys(ownFiles(dir.root)), listed)
    } finally {
      dir.drop()
    }
  })

/** The hosts a dated try has shown not to read settings in agents/; a folder that is not trusted reads none anywhere. */
function notReadingAgents(): string[] {
  const record = readFileSync(
    join(import.meta.dirname, '../../../docs/design/spike-s1-sandbox.md'),
    'utf8',
  )
  const table = /### Settings in `agents\/` \(AC-76\)([\s\S]*?)\n### /u.exec(record)?.[1] ?? ''
  const rows = table.split('\n').map((line) => line.split('|').map((cell) => cell.trim()))
  assert.ok(
    rows.some((row) => row[2] === 'shown'),
    'the record has a result to read',
  )
  return rows
    .filter((row) => row[2] === 'not shown' && !String(row[1]).includes('not trusted'))
    .map((row) =>
      String(row[1]).startsWith('Codex') ? '.codex/config.toml' : '.claude/settings.json',
    )
}

void test('AC-97: a tool shown not to read settings in agents/ keeps its file at the top; no record says so today', async () => {
  const dir = scratch()
  try {
    const atTop = notReadingAgents()
    existingRepository(dir.root)
    rmSync(join(dir.root, '.claude'), { recursive: true })
    await createProject(dir.root, draft as never, seams())
    for (const file of settingsFiles) {
      assert.equal(existsSync(join(dir.root, file)), atTop.includes(file), file)
      assert.equal(existsSync(join(dir.root, 'agents', file)), !atTop.includes(file), file)
    }
  } finally {
    dir.drop()
  }
})

/** Runs baori create with the draft in a folder and gives its printed lines. */
async function printedByCreate(root: string): Promise<string[]> {
  const file = draftFile(join(root, '..', `in-${basename(root)}`))
  const io = keep(root)
  try {
    assert.equal(await createCommand(createFlagsOf([root, '--draft', file]), io, seams()), 0)
  } finally {
    rmSync(dirname(file), { recursive: true, force: true })
  }
  return io.lines
}

void test('AC-80: in an existing repository create ends with the folder to open and what the top does without; a new project keeps its lines', async () => {
  const old = scratch()
  const fresh = scratch()
  try {
    existingRepository(old.root)
    assert.deepEqual((await printedByCreate(old.root)).slice(-2), [
      `Open ${join(old.root, 'agents')} in Claude Code or Codex to work on the agent; the rest of this repository keeps its own settings.`,
      'The sandbox, the git push refusal, the host list and the hidden keys do not apply in a session at the top of this repository.',
    ])
    gitRepo(fresh.root)
    const lines = await printedByCreate(fresh.root)
    assert.equal(lines.length, 2)
    assert.match(lines[0] ?? '', /^Wrote \d+ files\. Your app is in /u)
    assert.match(lines[1] ?? '', /^Next: cd agents, run npm install/u)
  } finally {
    old.drop()
    fresh.drop()
  }
})
