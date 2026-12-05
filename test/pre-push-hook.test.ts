import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { appendFileSync, cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { areasOf, runsBeforePushAndInCi } from './ci/checks.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const check = join(root, 'scripts/check-pre-push-hook.mjs')
const lefthook = join(root, 'node_modules/.bin/lefthook')
const PAQAD_BLOCK = `# paqad-ai git-workflow
if command -v paqad-ai >/dev/null 2>&1; then paqad-ai git-workflow check-push || exit 1; fi
`
const FAILING = 'pre-push:\n  jobs:\n    - name: the-gate-job\n      run: exit 1\n'
const author = ['-c', 'user.name=baori', '-c', 'user.email=baori@example.invalid']

interface Pushed {
  readonly status: number | null
  readonly output: string
}

const inRepo = (use: (dir: string) => void): void => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-hook-'))
  try {
    execFileSync('git', ['init', '-q', '-b', 'main', join(dir, 'work')])
    execFileSync('git', ['init', '-q', '--bare', join(dir, 'remote.git')])
    use(join(dir, 'work'))
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

const tracked = (dir: string, config = FAILING): void => {
  cpSync(join(root, '.githooks'), join(dir, '.githooks'), { recursive: true })
  writeFileSync(join(dir, 'lefthook.yml'), config)
  execFileSync('git', ['config', 'core.hooksPath', '.githooks'], { cwd: dir })
  execFileSync('git', ['remote', 'add', 'origin', '../remote.git'], { cwd: dir })
}

const paqadUpdate = (dir: string): void => {
  appendFileSync(join(dir, '.githooks/pre-push'), PAQAD_BLOCK)
}

const push = (dir: string, env: NodeJS.ProcessEnv): Pushed => {
  execFileSync('git', ['add', '-A'], { cwd: dir })
  execFileSync('git', [...author, 'commit', '-q', '--no-verify', '-m', 'x'], { cwd: dir })
  const done = spawnSync('git', ['push', 'origin', 'HEAD:main'], {
    cwd: dir,
    env,
    encoding: 'utf8',
  })
  return { status: done.status, output: `${done.stdout}${done.stderr}` }
}

const withLefthook = (): NodeJS.ProcessEnv => ({ ...process.env, LEFTHOOK_BIN: lefthook })
const noLefthook = (): NodeJS.ProcessEnv => {
  const env: NodeJS.ProcessEnv = { ...process.env, PATH: '/usr/bin:/bin' }
  delete env.LEFTHOOK_BIN
  return env
}

const judge = (dir: string): { status: number | null; stderr: string } => {
  const { status, stderr } = spawnSync('node', [check, dir], { encoding: 'utf8' })
  return { status, stderr }
}

void test('AC-32: given a pre-push hook to which paqad-ai update has appended a block, when a gate job fails, then git push exits non-zero', () => {
  inRepo((dir) => {
    tracked(dir)
    paqadUpdate(dir)
    const pushed = push(dir, withLefthook())
    assert.notEqual(pushed.status, 0, pushed.output)
    assert.match(pushed.output, /failed to push/)
  })
})

void test('AC-33: given a machine where lefthook is not installed, when the developer pushes, then the push is stopped with a message saying lefthook is missing', () => {
  inRepo((dir) => {
    tracked(dir, 'pre-push:\n  jobs:\n    - name: passes\n      run: exit 0\n')
    const pushed = push(dir, noLefthook())
    assert.notEqual(pushed.status, 0, pushed.output)
    assert.match(pushed.output, /lefthook is missing, so the pre-push checks cannot run/)
  })
})

void test('AC-34: given a failed gate job, when the push stops, then the failing job is named, and running paqad-ai update again leaves the hook failing closed', () => {
  inRepo((dir) => {
    tracked(dir)
    paqadUpdate(dir)
    paqadUpdate(dir)
    const pushed = push(dir, withLefthook())
    assert.notEqual(pushed.status, 0, pushed.output)
    assert.match(pushed.output, /the-gate-job/)
    assert.equal(judge(dir).status, 0)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: a passing gate lets the push through the tracked hook', () => {
  inRepo((dir) => {
    tracked(dir, 'pre-push:\n  jobs:\n    - name: passes\n      run: exit 0\n')
    paqadUpdate(dir)
    const pushed = push(dir, withLefthook())
    assert.equal(pushed.status, 0, pushed.output)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: this clone runs the tracked hook', () => {
  const { status, stderr } = judge(root)
  assert.equal(status, 0, stderr)
  assert.match(
    readFileSync(join(root, 'lefthook.yml'), 'utf8'),
    /^assert_lefthook_installed: true$/m,
  )
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: a clone whose git runs .git/hooks fails and names the fix', () => {
  inRepo((dir) => {
    const { status, stderr } = judge(dir)
    assert.equal(status, 1)
    assert.match(stderr, /not the tracked \.githooks\/pre-push/)
    assert.match(stderr, /git config core\.hooksPath \.githooks/)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: a line put before the hand-over to lefthook fails', () => {
  inRepo((dir) => {
    tracked(dir)
    const path = join(dir, '.githooks/pre-push')
    writeFileSync(path, readFileSync(path, 'utf8').replace('#!/bin/sh\n', '#!/bin/sh\ntrue\n'))
    const { status, stderr } = judge(dir)
    assert.equal(status, 1)
    assert.match(stderr, /does not hand the push to lefthook first/)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: a tracked hooks path with no pre-push hook fails', () => {
  inRepo((dir) => {
    tracked(dir)
    rmSync(join(dir, '.githooks/pre-push'))
    assert.match(judge(dir).stderr, /is missing, so git runs no pre-push check/)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: npm install points git at the tracked hooks, and the pre-commit job runs the check', () => {
  const scripts = (
    JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
  ).scripts
  assert.match(scripts.prepare ?? '', /git config core\.hooksPath \.githooks/)
  assert.match(
    readFileSync(join(root, 'lefthook.yml'), 'utf8'),
    /run: node scripts\/check-pre-push-hook\.mjs/,
  )
})

void test('the pre-push hook checks the listing, so a package edited after it was listed is caught before CI', () => {
  assert.equal(runsBeforePushAndInCi('npm run listing:check').area, 'listing')
  assert.ok(areasOf(['packages/connector-github/src/index.ts']).has('listing'))
})
