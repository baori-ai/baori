import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { release } from '../src/api.js'
import type { CliSeams } from '../src/cli/main.js'
import { releaseCommand } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import { currentEnvironment } from '../src/environments/current.js'
import { environmentsPath } from '../src/environments/load.js'
import { EnvironmentsRefusal } from '../src/environments/names.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject, type Scratch } from './release/release-projects.js'

// @obligation AC-137

const git = (root: string, ...args: string[]): void => {
  execFileSync('git', args, { cwd: root, stdio: 'ignore' })
}

const routes = [
  { branch: 'main', to: 'staging' },
  { branch: 'feature/*', to: 'feature-{match}' },
  { branch: 'feature-*', to: 'feature-{match}' },
  { tag: 'v*', to: 'production' },
  { tag: 'try-*', to: 'staging' },
]

const both = { staging: { rules: 'test' }, production: { rules: 'production' } }

/** A committed project on branch main, with an environments file unless told otherwise. */
function routedProject(doc: Record<string, unknown> | null = {}): Scratch {
  const scratch = shopProject()
  git(scratch.root, 'checkout', '-B', 'main')
  if (doc !== null) {
    mkdirSync(join(scratch.root, '.baori/config'), { recursive: true })
    const file = { schema_version: '1.0.0', doc_type: 'baori.environments', environments: both }
    writeFileSync(join(scratch.root, environmentsPath), JSON.stringify({ ...file, routes, ...doc }))
  }
  return scratch
}

const refused =
  (code: string) =>
  (error: unknown): boolean => {
    assert.ok(error instanceof EnvironmentsRefusal, String(error))
    assert.equal(error.code, code)
    assert.ok(error.next_step.length > 0)
    return true
  }

const run = async (scratch: Scratch, args: string[]) => {
  const io = keep(scratch.root)
  const code = await releaseCommand(releaseFlagsOf(args), io, commandSeams(scratch))
  return { code, out: io.lines.join('\n'), err: io.errors.join('\n') }
}

const shipped = (scratch: Scratch): boolean => existsSync(join(scratch.root, '.baori/ship/1'))

void test('AC-137: a branch a route matches chooses its environment, and the release says which and why', async () => {
  const scratch = routedProject()
  try {
    git(scratch.root, 'checkout', '-b', 'feature/Invoice_Bot')
    const { code, out } = await run(scratch, [])
    assert.equal(code, 0)
    assert.match(
      out,
      /This release goes to feature-invoice-bot, from the branch feature\/Invoice_Bot\./u,
    )
    assert.ok(shipped(scratch))
  } finally {
    scratch.drop()
  }
})

void test('AC-137: a tag a route matches chooses its environment on a checkout with no branch', async () => {
  const scratch = routedProject()
  try {
    git(scratch.root, 'tag', 'try-1')
    git(scratch.root, 'checkout', '--detach')
    const { code, out } = await run(scratch, [])
    assert.equal(code, 0)
    assert.match(out, /This release goes to staging, from the tag try-1\./u)
  } finally {
    scratch.drop()
  }
})

void test('AC-137: release --ci names the resolved environment in its one JSON line', async () => {
  const scratch = routedProject()
  try {
    git(scratch.root, 'checkout', '-b', 'feature/invoice')
    const { code, out } = await run(scratch, ['--ci'])
    assert.equal(code, 0, out)
    assert.equal(out.split('\n').length, 1)
    assert.equal((JSON.parse(out) as { environment: string }).environment, 'feature-invoice')
  } finally {
    scratch.drop()
  }
})

void test('AC-137: release --ci refuses a tag that leads to production and ships nothing', async () => {
  const scratch = routedProject()
  try {
    git(scratch.root, 'tag', 'v1')
    git(scratch.root, 'checkout', '--detach')
    const { code, out } = await run(scratch, ['--ci'])
    assert.equal(code, 1)
    assert.match(out, /production/u)
    assert.ok(!shipped(scratch))
  } finally {
    scratch.drop()
  }
})

void test('AC-137: an unmatched branch, a clash and a detached checkout are each refused and ship nothing', async () => {
  const cases: [string, (root: string) => void][] = [
    [
      'environment_no_route',
      (root) => {
        git(root, 'checkout', '-b', 'chore/tidy')
      },
    ],
    [
      'environment_name_clash',
      (root) => {
        git(root, 'branch', 'feature/invoice')
        git(root, 'checkout', '-b', 'feature-invoice')
      },
    ],
    [
      'environment_no_ref',
      (root) => {
        git(root, 'checkout', '--detach')
      },
    ],
  ]
  for (const [code, arrange] of cases) {
    const scratch = routedProject()
    try {
      arrange(scratch.root)
      await assert.rejects(run(scratch, []), refused(code))
      const ci = await run(scratch, ['--ci'])
      assert.equal(ci.code, 1)
      assert.match(ci.out, new RegExp(code, 'u'))
      assert.ok(!shipped(scratch))
    } finally {
      scratch.drop()
    }
  }
})

void test('AC-137: tags that lead to two environments are refused, and tags that agree are not', async () => {
  const scratch = routedProject()
  try {
    git(scratch.root, 'tag', 'try-1')
    git(scratch.root, 'tag', 'try-2')
    git(scratch.root, 'checkout', '--detach')
    assert.equal((await currentEnvironment(scratch.root))?.name, 'staging')
    git(scratch.root, 'tag', 'v1')
    await assert.rejects(currentEnvironment(scratch.root), refused('environment_many_tags'))
  } finally {
    scratch.drop()
  }
})

void test('AC-137: no branch falls to production, not even as the only environment of the file', async () => {
  const scratch = routedProject({ environments: { live: { rules: 'production' } }, routes: [] })
  try {
    await assert.rejects(run(scratch, []), refused('environment_name_reserved'))
    assert.ok(!shipped(scratch))
  } finally {
    scratch.drop()
  }
})

void test('AC-137: a tag that leads to production still needs the strict signature of a person', async () => {
  const scratch = routedProject()
  try {
    git(scratch.root, 'tag', 'v1')
    git(scratch.root, 'checkout', '--detach')
    assert.equal((await currentEnvironment(scratch.root))?.name, 'production')
    await assert.rejects(run(scratch, []))
    assert.ok(!shipped(scratch))
  } finally {
    scratch.drop()
  }
})

void test('AC-137: --env wins over the branch, and a project with no environments file keeps its default', async () => {
  const named = routedProject()
  const plain = routedProject(null)
  try {
    git(named.root, 'checkout', '-b', 'chore/tidy')
    const one = await run(named, ['--env', 'staging'])
    assert.equal(one.code, 0)
    assert.doesNotMatch(one.out, /This release goes to/u)
    assert.equal(releaseFlagsOf(['--env', 'staging']).fromRef, undefined)
    assert.equal(await currentEnvironment(plain.root), undefined)
    assert.equal((await run(plain, [])).code, 0)
  } finally {
    named.drop()
    plain.drop()
  }
})

void test('AC-137: a branch only origin has takes part in a clash', async () => {
  const scratch = routedProject()
  try {
    git(scratch.root, 'update-ref', 'refs/remotes/origin/feature/invoice', 'HEAD')
    git(scratch.root, 'checkout', '-b', 'feature-invoice')
    await assert.rejects(currentEnvironment(scratch.root), refused('environment_name_clash'))
  } finally {
    scratch.drop()
  }
})

void test('AC-137: release() from the package reads the branch when it is given no environment', async () => {
  const scratch = routedProject()
  try {
    git(scratch.root, 'checkout', '-b', 'chore/tidy')
    const { release: seam, buildGuard } = commandSeams(scratch)
    const seams = { buildGuard, release: seam } as unknown as CliSeams
    await assert.rejects(
      release({ projectRoot: scratch.root }, keep(scratch.root), seams),
      refused('environment_no_route'),
    )
  } finally {
    scratch.drop()
  }
})
