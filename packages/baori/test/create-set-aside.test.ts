// @obligation AC-33
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  type LeaveSeams,
  leaveCommand,
  leaveFlagsOf,
  leaveSeams,
} from '../src/cli/leave/leave-command.js'
import { GitRefusal, gitCommitter } from '../src/set-aside/git.js'
import { SET_ASIDE_FILE, setAsideReader } from '../src/set-aside/reader.js'
import { keep } from './cli-support.js'
import { scratch } from './create/create-support.js'

const git = (cwd: string, ...args: string[]): string => {
  const ran = spawnSync('git', args, { cwd, encoding: 'utf8' })
  assert.equal(ran.status, 0, ran.stderr)
  return ran.stdout
}

/** A repository with the app under agents/, its .gitignore from create, and one commit. */
function repository(root: string): string {
  const app = join(root, 'agents')
  mkdirSync(app)
  git(root, 'init', '-q', '-b', 'main')
  git(root, 'config', 'user.name', 'Test')
  git(root, 'config', 'user.email', 'test@example.com')
  git(root, 'config', 'commit.gpgsign', 'false')
  writeFileSync(join(app, 'baori.config.ts'), '')
  writeFileSync(join(app, '.gitignore'), '.baori/*\n!.baori/pinned/\n')
  mkdirSync(join(app, '.baori'))
  git(root, 'add', '-A')
  git(root, 'commit', '-q', '-m', 'start')
  return app
}

const seamsWith = (answers: boolean[] = []): LeaveSeams => ({
  ...leaveSeams(() => Promise.resolve(answers.shift() ?? false)),
  clock: () => new Date('2026-11-27T12:00:00Z'),
})

void test('AC-33: baori leave, confirmed, commits .baori/set-aside and the reader returns true', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    const io = keep(app)
    assert.equal(await leaveCommand(leaveFlagsOf([]), io, seamsWith([true])), 0)
    assert.match(git(dir.root, 'log', '-1', '--format=%s'), /^Move this project to Paqad/)
    assert.equal(git(app, 'status', '--porcelain'), '')
    assert.match(git(app, 'show', 'HEAD:agents/.gitignore'), /^!\.baori\/set-aside$/m)
    assert.equal(await setAsideReader().isSetAside(app), true)
    assert.match(String(io.lines[0]), /^Committed \.baori\/set-aside\./)
  } finally {
    dir.drop()
  }
})

void test('AC-33: an uncommitted .baori/set-aside reads false', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    writeFileSync(join(app, SET_ASIDE_FILE), 'copied by hand\n')
    assert.equal(await setAsideReader().isSetAside(app), false)
  } finally {
    dir.drop()
  }
})

void test('AC-33: a set-aside file outside git reads false', async () => {
  const dir = scratch()
  try {
    mkdirSync(join(dir.root, '.baori'))
    writeFileSync(join(dir.root, SET_ASIDE_FILE), 'x\n')
    assert.equal(await setAsideReader().isSetAside(dir.root), false)
  } finally {
    dir.drop()
  }
})

void test('AC-33: baori leave --undo removes the marker with a commit and the reader returns false', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    await leaveCommand(leaveFlagsOf(['--yes']), keep(app), seamsWith())
    const io = keep(app)
    assert.equal(await leaveCommand(leaveFlagsOf(['--undo']), io, seamsWith()), 0)
    assert.equal(existsSync(join(app, SET_ASIDE_FILE)), false)
    assert.match(git(dir.root, 'log', '-1', '--format=%s'), /^Move this project back to Baori/)
    assert.equal(await setAsideReader().isSetAside(app), false)
    assert.match(String(io.lines[0]), /^Removed \.baori\/set-aside with a commit/)
  } finally {
    dir.drop()
  }
})

void test('AC-33: baori leave --undo on a project not set aside changes nothing', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    const io = keep(app)
    assert.equal(await leaveCommand(leaveFlagsOf(['--undo']), io, seamsWith()), 0)
    assert.match(String(io.lines[0]), /nothing to undo/)
  } finally {
    dir.drop()
  }
})

void test('AC-33: baori leave on a project already set aside says so and commits nothing', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    await leaveCommand(leaveFlagsOf(['--yes']), keep(app), seamsWith())
    const io = keep(app)
    assert.equal(await leaveCommand(leaveFlagsOf(['--yes']), io, seamsWith()), 0)
    assert.match(String(io.lines[0]), /already set aside/)
  } finally {
    dir.drop()
  }
})

void test('AC-33: baori leave answered no writes nothing', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    const io = keep(app)
    assert.equal(await leaveCommand(leaveFlagsOf([]), io, seamsWith([false])), 1)
    assert.equal(existsSync(join(app, SET_ASIDE_FILE)), false)
    assert.match(String(io.errors[0]), /Nothing changed/)
  } finally {
    dir.drop()
  }
})

void test('AC-33: baori leave with no terminal and no --yes asks for --yes', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    const io = keep(app)
    const seams = { ...seamsWith(), confirm: undefined }
    assert.equal(await leaveCommand(leaveFlagsOf([]), io, seams), 1)
    assert.match(String(io.errors[0]), /Run baori leave --yes to confirm/)
  } finally {
    dir.drop()
  }
})

const withCase = (app: string): void => {
  mkdirSync(join(app, '.baori', 'cases'), { recursive: true })
  writeFileSync(join(app, '.baori', 'cases', 'C-1.yaml'), 'made: up\n')
}

void test('AC-33: baori leave deletes the real cases only when the person says yes', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    withCase(app)
    const io = keep(app)
    assert.equal(await leaveCommand(leaveFlagsOf([]), io, seamsWith([true, true])), 0)
    assert.equal(existsSync(join(app, '.baori', 'cases')), false)
    assert.match(String(io.lines[0]), /Deleted the real customer cases/)
  } finally {
    dir.drop()
  }
})

void test('AC-33: baori leave --yes keeps the real cases unless --delete-cases is given', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    withCase(app)
    const io = keep(app)
    const seams = { ...seamsWith(), confirm: undefined }
    assert.equal(await leaveCommand(leaveFlagsOf(['--yes']), io, seams), 0)
    assert.ok(existsSync(join(app, '.baori', 'cases', 'C-1.yaml')))
    assert.match(String(io.lines[0]), /stay in \.baori\/cases\//)
  } finally {
    dir.drop()
  }
})

void test('AC-33: baori leave outside the app folder points to it', async () => {
  const dir = scratch()
  try {
    const io = keep(dir.root)
    assert.equal(await leaveCommand(leaveFlagsOf([]), io, seamsWith()), 1)
    assert.match(String(io.errors[0]), /Run baori leave in the app folder/)
  } finally {
    dir.drop()
  }
})

void test('AC-33: baori leave takes only its own flags', () => {
  assert.throws(() => leaveFlagsOf(['--force']), /baori leave has no flag --force/)
  assert.throws(() => leaveFlagsOf(['now']), /baori leave takes no names/)
  assert.deepEqual(leaveFlagsOf(['--undo', '--delete-cases']), {
    undo: true,
    yes: false,
    deleteCases: true,
  })
})

void test('AC-33: a git step that fails says what git said and the next step', async () => {
  const failing = (fail: 'add' | 'commit') =>
    gitCommitter((_cwd, args) => ({
      status: args[0] === fail ? 1 : 0,
      stdout: '',
      stderr: args[0] === fail ? 'paths are ignored' : '',
    }))
  await assert.rejects(failing('add').commit('/x', ['a'], 'm'), (error: unknown) => {
    assert.ok(error instanceof GitRefusal)
    assert.match(error.message, /could not stage a\. Git said: paths are ignored\. Fix what git/)
    return true
  })
  await assert.rejects(failing('commit').commit('/x', ['a'], 'm'), /could not commit a/)
  const silent = gitCommitter(() => ({ status: 1, stdout: '', stderr: '' }))
  await assert.rejects(silent.commit('/x', ['a'], 'm'), /Git said: nothing\./)
})

void test('AC-33: the real leave seams read the real clock', () => {
  assert.ok(leaveSeams(undefined).clock() instanceof Date)
})

// @obligation AC-33
void test('AC-33: baori leave writes a missing .gitignore, and leaves a complete one alone the second time', async () => {
  const dir = scratch()
  try {
    const app = repository(dir.root)
    git(dir.root, 'rm', '-q', 'agents/.gitignore')
    git(dir.root, 'commit', '-q', '-m', 'no ignore file')
    assert.equal(await leaveCommand(leaveFlagsOf(['--yes']), keep(app), seamsWith()), 0)
    assert.match(git(app, 'show', 'HEAD:agents/.gitignore'), /^!\.baori\/set-aside$/m)
    assert.equal(await leaveCommand(leaveFlagsOf(['--undo']), keep(app), seamsWith()), 0)
    const io = keep(app)
    assert.equal(await leaveCommand(leaveFlagsOf(['--yes']), io, seamsWith()), 0)
    assert.equal(await setAsideReader().isSetAside(app), true)
    assert.equal(git(app, 'status', '--porcelain'), '')
  } finally {
    dir.drop()
  }
})
