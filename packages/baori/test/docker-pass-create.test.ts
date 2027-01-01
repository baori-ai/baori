// @obligation AC-101
// @obligation AC-103
// @obligation AC-104
// @obligation AC-105
// @obligation AC-106
// @obligation AC-109
// @obligation AC-110
// @obligation AC-111
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { main } from '../src/cli/main.js'
import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { createProject } from '../src/create/create.js'
import { CreateRefusal } from '../src/create/errors.js'
import { CASES_DENY, CASES_SANDBOX_DENY, hostSettingsText } from '../src/sandbox/host-settings.js'
import { sandboxSettingsWriter } from '../src/sandbox/writer.js'
import { startWorker } from '../src/worker/index.js'
import { keep, gitRepo } from './cli-support.js'
import { draft, draftFile, scratch, seams, tree } from './create/create-support.js'
import { post } from './worker-support.js'

const second = { ...draft, name: 'billing-helper' }
/** A connection such as Shopify needs a site the person fills in, so the build proof uses a draft with none. */
const offline = { ...draft, connections: [] }

/** A folder beside the fixtures, so `baori` and `zod` resolve from the repository's node_modules; its own git repository. */
function insideRepo(): { root: string; drop: () => void } {
  const fixtures = fileURLToPath(new URL('./__fixtures__/', import.meta.url))
  const root = mkdtempSync(join(fixtures, 'tmp-create-'))
  gitRepo(root)
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

function gitIn(root: string, args: string[]): { status: number | null; text: string } {
  const ran = spawnSync(
    'git',
    ['-c', 'user.name=t', '-c', 'user.email=t@example.invalid', ...args],
    { cwd: root, encoding: 'utf8' },
  )
  return { status: ran.status, text: `${ran.stdout}${ran.stderr}` }
}

/** Points each `from 'baori'` of the written app at this checkout's src, so the build sees one Agent class. */
function toSource(app: string): void {
  const index = fileURLToPath(new URL('../src/index.js', import.meta.url))
  for (const path of Object.keys(tree(app)).filter((one) => one.endsWith('.ts'))) {
    const file = join(app, path)
    const link = relative(dirname(file), index)
    writeFileSync(file, readFileSync(file, 'utf8').replaceAll("from 'baori'", `from '${link}'`))
  }
}

const missingTool = {
  platform: 'linux' as const,
  run: () => ({ status: null, error: Object.assign(new Error('gone'), { code: 'ENOENT' }) }),
}

void test('AC-101: a project made by create builds, and its agent runs once on fakes', async () => {
  const dir = insideRepo()
  try {
    const file = draftFile(join(dir.root, '..', `in-${String(process.pid)}`), offline)
    const code = await createCommand(
      createFlagsOf([dir.root, '--draft', file]),
      keep(dir.root),
      seams(),
    )
    rmSync(join(file, '..'), { recursive: true, force: true })
    assert.equal(code, 0)
    const app = join(dir.root, 'agents')
    toSource(app)
    const io = keep(app)
    assert.equal(await main(['build'], io), 0, io.errors.join('\n'))
    assert.ok(existsSync(join(app, '.baori', 'plans', 'refund-helper.json')))
    const { plan } = await compileWithWarnings({ root: app, agent: 'refund-helper' })
    const worker = await startWorker({ root: app, plan, port: 0 })
    try {
      const answer = await post(worker, '/execute', {
        agent: 'refund-helper',
        path: 'readRequest',
        input: { orderId: 'A-1' },
        context: {},
      })
      assert.equal(answer.status, 200, answer.text)
      assert.equal(answer.json.error, undefined, answer.text)
    } finally {
      await worker.stop()
    }
    const pkg = JSON.parse(readFileSync(join(app, 'package.json'), 'utf8')) as {
      dependencies: Record<string, string>
    }
    assert.ok('zod' in pkg.dependencies)
  } finally {
    dir.drop()
  }
})

void test('AC-103: a create stopped before agents/ finishes on the rerun, and a differing file stops it by name', async () => {
  const dir = scratch()
  try {
    await createProject(dir.root, draft as never, seams())
    rmSync(join(dir.root, 'agents'), { recursive: true })
    const settings = readFileSync(join(dir.root, '.claude', 'settings.json'), 'utf8')
    const again = await createProject(dir.root, draft as never, seams())
    assert.ok(existsSync(join(dir.root, 'agents', 'baori.config.ts')))
    assert.ok(again.written.every((path) => path.startsWith('agents/')))
    assert.equal(readFileSync(join(dir.root, '.claude', 'settings.json'), 'utf8'), settings)

    rmSync(join(dir.root, 'agents'), { recursive: true })
    writeFileSync(join(dir.root, '.codex', 'config.toml'), 'mine = true\n')
    await assert.rejects(createProject(dir.root, draft as never, seams()), (error: unknown) => {
      assert.ok(error instanceof CreateRefusal)
      assert.equal(error.code, 'create_conflict')
      assert.match(error.message, /\.codex\/config\.toml/)
      assert.doesNotMatch(error.message, /\.claude/)
      return true
    })
    assert.equal(existsSync(join(dir.root, 'agents')), false)
  } finally {
    dir.drop()
  }
})

void test('AC-104: a second app in a new git repository leaves .paqad/ and the settings at the top as they are and takes its own settings in its agents/', async () => {
  const dir = scratch()
  try {
    gitRepo(dir.root)
    await createProject(dir.root, draft as never, seams())
    const before = tree(dir.root)
    const sub = join(dir.root, 'services', 'billing')
    const made = await createProject(sub, second as never, seams())
    assert.ok(existsSync(join(sub, 'agents', 'baori.config.ts')))
    for (const folder of ['.paqad', '.claude', '.codex'])
      assert.equal(existsSync(join(sub, folder)), false, folder)
    assert.ok(made.written.every((path) => path.startsWith('agents/')))
    for (const file of ['.claude/settings.json', '.codex/config.toml'])
      assert.ok(existsSync(join(sub, 'agents', file)), file)
    for (const [path, text] of Object.entries(before))
      assert.equal(readFileSync(join(dir.root, path), 'utf8'), text, path)
    assert.match(readFileSync(join(dir.root, '.claude', 'settings.json'), 'utf8'), /git push/)
  } finally {
    dir.drop()
  }
})

void test('AC-104: the first app in a subfolder of a repository puts .paqad/ at the top level and the settings in its agents/', async () => {
  const dir = scratch()
  try {
    gitRepo(dir.root)
    const sub = join(dir.root, 'services', 'billing')
    await createProject(sub, second as never, seams())
    assert.ok(existsSync(join(dir.root, '.paqad', 'configs', 'bundle.yaml')))
    assert.equal(existsSync(join(dir.root, '.claude')), false)
    assert.ok(existsSync(join(sub, 'agents', '.claude', 'settings.json')))
    assert.equal(existsSync(join(sub, '.paqad')), false)
    assert.equal(existsSync(join(sub, '.claude')), false)
  } finally {
    dir.drop()
  }
})

void test('AC-105: with the sandbox tool missing, create writes the project, exits 1 and says the fix', async () => {
  const dir = scratch()
  try {
    const failing = { ...seams(), sandbox: sandboxSettingsWriter(missingTool) }
    const io = keep(dir.root)
    const code = await createCommand(
      createFlagsOf([
        'project',
        '--draft',
        draftFile(join(dir.root, '..', `in-${String(process.pid)}`)),
      ]),
      io,
      failing,
    )
    assert.equal(code, 1)
    assert.ok(existsSync(join(dir.root, 'project', 'agents', 'baori.config.ts')))
    assert.deepEqual(io.errors.slice(0, 2), [
      'Baori stopped before doing any work: the sandbox cannot start (sandbox_unavailable).',
      'The sandbox tool bwrap is not installed. Install it, then start the session again.',
    ])
  } finally {
    dir.drop()
  }
})

void test('AC-109: create writes an executable pre-commit hook that names the path, the fix and --no-verify; another hook is left alone', async () => {
  const dir = scratch()
  const other = scratch()
  try {
    gitRepo(dir.root)
    await createProject(dir.root, draft as never, seams())
    const hook = join(dir.root, '.git', 'hooks', 'pre-commit')
    assert.ok((statSync(hook).mode & 0o111) !== 0)
    const text = readFileSync(hook, 'utf8')
    assert.match(text, /git rm --cached \$path/)
    assert.match(text, /--no-verify skips this check/)

    gitRepo(other.root)
    mkdirSync(join(other.root, '.git', 'hooks'), { recursive: true })
    writeFileSync(join(other.root, '.git', 'hooks', 'pre-commit'), '#!/bin/sh\nexit 0\n')
    chmodSync(join(other.root, '.git', 'hooks', 'pre-commit'), 0o755)
    const io = keep(other.root)
    await createCommand(
      createFlagsOf([
        other.root,
        '--draft',
        draftFile(join(other.root, '..', `in-${String(process.pid)}`)),
      ]),
      io,
      seams(),
    )
    assert.equal(
      readFileSync(join(other.root, '.git', 'hooks', 'pre-commit'), 'utf8'),
      '#!/bin/sh\nexit 0\n',
    )
    assert.ok(io.lines.some((line) => /pre-commit hook.*\.baori\/cases\//.test(line)))
  } finally {
    dir.drop()
    other.drop()
  }
})

void test('AC-110: git add -f of a saved case followed by git commit fails and names the path; other files commit', async () => {
  const dir = scratch()
  try {
    gitRepo(dir.root)
    await createProject(dir.root, draft as never, seams())
    mkdirSync(join(dir.root, 'agents', '.baori', 'cases'), { recursive: true })
    const saved = 'agents/.baori/cases/C-01.json'
    writeFileSync(join(dir.root, saved), '{}\n')
    assert.equal(gitIn(dir.root, ['add', '-f', saved]).status, 0)
    const refused = gitIn(dir.root, ['commit', '-m', 'case'])
    assert.notEqual(refused.status, 0)
    assert.ok(refused.text.includes(saved), refused.text)
    assert.equal(gitIn(dir.root, ['rm', '--cached', saved]).status, 0)
    assert.equal(gitIn(dir.root, ['add', '.paqad']).status, 0)
    assert.equal(gitIn(dir.root, ['commit', '-m', 'ok']).status, 0)
  } finally {
    dir.drop()
  }
})

/** A project made before this change: settings without the saved-case deny, plus a user entry. */
function oldProject(root: string, settings: string): string {
  mkdirSync(join(root, '.claude'), { recursive: true })
  writeFileSync(join(root, 'baori.config.ts'), '')
  const file = join(root, '.claude', 'settings.json')
  writeFileSync(file, settings)
  return file
}

void test('AC-111: baori sandbox:check merges the saved-case deny into an older project and removes nothing', async () => {
  const dir = scratch()
  try {
    gitRepo(dir.root)
    const old = JSON.parse(hostSettingsText('claude-code')) as {
      permissions: { deny: string[] }
      sandbox: { filesystem: { denyRead?: string[] } }
    }
    old.permissions.deny = old.permissions.deny.filter((entry) => !entry.includes('cases'))
    old.permissions.deny.push('Bash(rm:*)')
    delete old.sandbox.filesystem.denyRead
    const file = oldProject(dir.root, JSON.stringify(old))
    await main(['sandbox:check'], keep(dir.root))
    const merged = JSON.parse(readFileSync(file, 'utf8')) as typeof old
    for (const entry of [...CASES_DENY, 'Bash(rm:*)', 'Bash(git push:*)'])
      assert.ok(merged.permissions.deny.includes(entry), entry)
    assert.deepEqual(merged.sandbox.filesystem.denyRead, [CASES_SANDBOX_DENY])
    const once = readFileSync(file, 'utf8')
    await main(['sandbox:check'], keep(dir.root))
    assert.equal(readFileSync(file, 'utf8'), once)
  } finally {
    dir.drop()
  }
})

void test('AC-106: baori sandbox:check, the session-start hook, refuses with the same two gate sentences when the tool is missing', async () => {
  const dir = scratch()
  const was = process.env.PATH
  try {
    gitRepo(dir.root)
    oldProject(dir.root, JSON.stringify(JSON.parse(hostSettingsText('claude-code'))))
    process.env.PATH = ''
    const io = keep(dir.root)
    const code = await main(['sandbox:check'], io)
    if (process.platform === 'win32') return
    assert.equal(code, 1, io.errors.join('\n'))
    assert.equal(
      io.errors[0],
      'Baori stopped before doing any work: the sandbox cannot start (sandbox_unavailable).',
    )
    assert.match(
      String(io.errors[1]),
      /^The sandbox tool \S+ is not installed\. Install it, then start the session again\.$/u,
    )
  } finally {
    if (was === undefined) delete process.env.PATH
    else process.env.PATH = was
    dir.drop()
  }
})
