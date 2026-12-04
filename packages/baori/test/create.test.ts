// @obligation AC-28
// @obligation AC-29
// @obligation AC-30
// @obligation AC-31
// @obligation AC-38
// @obligation AC-39
// @obligation AC-107
import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync, renameSync, writeFileSync } from 'node:fs'
import { basename, join } from 'node:path'
import { test } from 'node:test'

import { createCommand, createFlagsOf } from '../src/cli/create/create-command.js'
import { createProject } from '../src/create/create.js'
import { CreateRefusal } from '../src/create/errors.js'
import { camelCase } from '../src/names.js'
import { keep } from './cli-support.js'
import { draft, draftFile, scratch, seams, tree } from './create/create-support.js'

const listed = [
  '.claude/settings.json',
  '.codex/config.toml',
  '.paqad/configs/bundle.yaml',
  '.paqad/configs/models.yaml',
  '.paqad/configs/paqad.yaml',
  '.paqad/project-profile.yaml',
  'agents/.baori/draft.json',
  'agents/.baori/step-tests.json',
  'agents/.gitattributes',
  'agents/.gitignore',
  'agents/AGENTS.md',
  'agents/CLAUDE.md',
  'agents/app/refund-helper/agents/refund-helper/RefundHelper.ts',
  'agents/app/refund-helper/agents/refund-helper/agent.yaml',
  'agents/app/refund-helper/steps/Approve.ts',
  'agents/app/refund-helper/steps/FindOrder.ts',
  'agents/app/refund-helper/steps/ReadRequest.ts',
  'agents/baori.config.ts',
  'agents/config/connections.ts',
  'agents/entries/agents.ts',
  'agents/package.json',
  'agents/tsconfig.json',
]

async function created(folder: string, at: string) {
  const io = keep(at)
  const code = await createCommand(
    createFlagsOf([folder, '--draft', draftFile(join(at, '..', 'in'))]),
    io,
    seams(),
  )
  return { code, io }
}

void test('AC-28 (PI-06): create in an empty folder writes every listed file under agents/ and prints where and what is next', async () => {
  const dir = scratch()
  try {
    const { code, io } = await created('project', dir.root)
    assert.equal(code, 0)
    const project = join(dir.root, 'project')
    assert.deepEqual(Object.keys(tree(project)), listed)
    assert.equal(
      io.lines[0],
      `Wrote ${String(listed.length)} files. Your app is in ${join(project, 'agents')}.`,
    )
    assert.match(String(io.lines[1]), /^Next: cd project\/agents, .* draft view at 0 of 3 steps/)
  } finally {
    dir.drop()
  }
})

void test('AC-28: the written files hold the draft, the keep lines, the case line ending and the one declared plugin', async () => {
  const dir = scratch()
  try {
    await created('p', dir.root)
    const files = tree(join(dir.root, 'p'))
    assert.deepEqual(JSON.parse(String(files['agents/.baori/draft.json'])), draft)
    assert.deepEqual(JSON.parse(String(files['agents/.baori/step-tests.json'])), {
      results: draft.steps.map((step) => ({ step: camelCase(step.id), passed: 0, failed: 0 })),
    })
    assert.match(String(files['agents/.gitignore']), /^!\.baori\/set-aside$/m)
    assert.match(String(files['agents/.gitignore']), /^!\.baori\/config\/$/m)
    assert.equal(files['agents/.gitattributes'], '.baori/cases/*.yaml text eol=lf\n')
    const pkg = JSON.parse(String(files['agents/package.json'])) as {
      dependencies: Record<string, string>
    }
    assert.ok('baori' in pkg.dependencies)
    assert.match(String(files['.claude/settings.json']), /"baori@eliyce": true/)
    assert.doesNotMatch(Object.values(files).join('\n'), /hud|claude-(opus|sonnet|haiku)/)
    assert.match(
      String(files['agents/app/refund-helper/steps/ReadRequest.ts']),
      /Draft \(ai step\)/,
    )
  } finally {
    dir.drop()
  }
})

void test('AC-29: create writes under agents/ in a folder whose path holds spaces', async () => {
  const dir = scratch('baori create spaces ')
  try {
    const { code, io } = await created('my project', dir.root)
    assert.equal(code, 0)
    assert.ok(existsSync(join(dir.root, 'my project', 'agents', 'baori.config.ts')))
    assert.match(String(io.lines[1]), /^Next: cd "my project\/agents",/)
  } finally {
    dir.drop()
  }
})

void test('AC-29: create beside an existing .paqad/ writes the app under agents/ and leaves .paqad/ as it was', async () => {
  const dir = scratch()
  try {
    mkdirSync(join(dir.root, '.paqad'))
    writeFileSync(join(dir.root, '.paqad', 'project-profile.yaml'), 'mine\n')
    writeFileSync(join(dir.root, 'composer.json'), '{}\n')
    await createProject(dir.root, draft as never, seams())
    assert.equal(readFileSync(join(dir.root, '.paqad', 'project-profile.yaml'), 'utf8'), 'mine\n')
    assert.ok(existsSync(join(dir.root, 'agents', 'baori.config.ts')))
  } finally {
    dir.drop()
  }
})

/** A bundle file, so a Baori project counts as complete and create refuses it rather than adding the file. */
function withBundle(root: string): void {
  mkdirSync(join(root, '.paqad', 'configs'), { recursive: true })
  writeFileSync(join(root, '.paqad', 'configs', 'bundle.yaml'), 'plugin_id: baori@eliyce\n')
}

const refusals: readonly [string, (root: string) => void, string][] = [
  [
    'an existing agents/ folder',
    (root) => {
      mkdirSync(join(root, 'agents'))
    },
    'create_agents_exists',
  ],
  [
    'an existing Baori project at the root',
    (root) => {
      writeFileSync(join(root, 'baori.config.ts'), '')
      withBundle(root)
    },
    'create_project_exists',
  ],
  [
    'an existing Baori app under agents/',
    (root) => {
      mkdirSync(join(root, 'agents'))
      writeFileSync(join(root, 'agents', 'baori.config.ts'), '')
      withBundle(root)
    },
    'create_project_exists',
  ],
]

for (const [given, arrange, code] of refusals)
  void test(`AC-29: create refuses ${given} with ${code} and writes nothing`, async () => {
    const dir = scratch()
    try {
      arrange(dir.root)
      const before = tree(dir.root)
      await assert.rejects(createProject(dir.root, draft as never, seams()), (error: unknown) => {
        assert.ok(error instanceof CreateRefusal)
        assert.equal(error.code, code)
        assert.match(error.message, /nothing was written/i)
        return true
      })
      assert.deepEqual(tree(dir.root), before)
    } finally {
      dir.drop()
    }
  })

void test('AC-30: create names a conflicting file and the next step and leaves the folder unchanged', async () => {
  const dir = scratch()
  try {
    mkdirSync(join(dir.root, '.claude'))
    writeFileSync(join(dir.root, '.claude', 'settings.json'), '{"mine":true}\n')
    writeFileSync(join(dir.root, 'README.md'), 'hello\n')
    const before = tree(dir.root)
    await assert.rejects(createProject(dir.root, draft as never, seams()), (error: unknown) => {
      assert.ok(error instanceof CreateRefusal)
      assert.equal(error.code, 'create_conflict')
      assert.match(error.message, /\.claude\/settings\.json/)
      assert.match(error.next_step, /Move them aside/)
      return true
    })
    assert.deepEqual(tree(dir.root), before)
  } finally {
    dir.drop()
  }
})

void test('AC-30: a second create run refuses and writes nothing twice', async () => {
  const dir = scratch()
  try {
    await createProject(dir.root, draft as never, seams())
    const once = tree(dir.root)
    await assert.rejects(createProject(dir.root, draft as never, seams()), CreateRefusal)
    assert.deepEqual(tree(dir.root), once)
  } finally {
    dir.drop()
  }
})

void test('AC-31: a create stopped after writing to the temp folder leaves no agents/ and no temp folder', async () => {
  const dir = scratch()
  const temps: string[] = []
  try {
    const stopping = {
      ...seams(temps),
      sandbox: {
        write: () => Promise.reject(new Error('stopped')),
        check: () => Promise.resolve({ ok: true as const }),
      },
    }
    await assert.rejects(createProject(dir.root, draft as never, stopping), /stopped/)
    assert.deepEqual(tree(dir.root), {})
    assert.equal(existsSync(join(dir.root, 'agents')), false)
    assert.equal(temps.length, 1)
    assert.equal(existsSync(String(temps[0])), false)
  } finally {
    dir.drop()
  }
})

void test('AC-31: a move that fails at agents/ takes back what it moved, so the folder is as before', async () => {
  const dir = scratch()
  try {
    writeFileSync(join(dir.root, 'README.md'), 'hello\n')
    const before = tree(dir.root)
    const renamed: string[] = []
    const rename = (from: string, to: string): void => {
      if (basename(to) === 'agents') throw new Error('disk full')
      renameSync(from, to)
      renamed.push(basename(to))
    }
    await assert.rejects(
      createProject(dir.root, draft as never, { ...seams(), rename }),
      /disk full/,
    )
    assert.deepEqual(renamed, ['.claude', '.codex', '.paqad'])
    assert.deepEqual(tree(dir.root), before)
  } finally {
    dir.drop()
  }
})

void test('AC-31: across disks the move copies beside the target and ends with one rename', async () => {
  const dir = scratch()
  try {
    const rename = (from: string, to: string): void => {
      if (!basename(from).startsWith('.baori-create-'))
        throw Object.assign(new Error('cross-device link'), { code: 'EXDEV' })
      renameSync(from, to)
    }
    await createProject(dir.root, draft as never, { ...seams(), rename })
    assert.ok(existsSync(join(dir.root, 'agents', 'baori.config.ts')))
    assert.deepEqual(
      Object.keys(tree(dir.root)).filter((path) => path.includes('.baori-create-')),
      [],
    )
  } finally {
    dir.drop()
  }
})

void test('AC-31: a move that fails for another reason is not retried as a copy', async () => {
  const dir = scratch()
  try {
    const rename = (): void => {
      throw Object.assign(new Error('not allowed'), { code: 'EPERM' })
    }
    await assert.rejects(
      createProject(dir.root, draft as never, { ...seams(), rename }),
      /not allowed/,
    )
    assert.deepEqual(tree(dir.root), {})
  } finally {
    dir.drop()
  }
})

void test('AC-29: create merges into a host folder that exists without the settings file', async () => {
  const dir = scratch()
  try {
    mkdirSync(join(dir.root, '.codex'))
    writeFileSync(join(dir.root, '.codex', 'notes.md'), 'mine\n')
    await createProject(dir.root, draft as never, seams())
    assert.equal(readFileSync(join(dir.root, '.codex', 'notes.md'), 'utf8'), 'mine\n')
    assert.ok(existsSync(join(dir.root, '.codex', 'config.toml')))
  } finally {
    dir.drop()
  }
})

void test('AC-107: the agents/ refusal names baori create <parent> to place the app elsewhere, and create has no --app flag', async () => {
  const dir = scratch()
  try {
    mkdirSync(join(dir.root, 'agents'))
    writeFileSync(join(dir.root, 'agents', 'other.py'), 'print(1)\n')
    await assert.rejects(createProject(dir.root, draft as never, seams()), (error: unknown) => {
      assert.ok(error instanceof CreateRefusal)
      assert.equal(error.code, 'create_agents_exists')
      assert.match(error.next_step, /baori create <parent>/)
      return true
    })
    assert.throws(() => createFlagsOf(['--app', 'x', '--draft', 'd.json']), /baori create takes/)
  } finally {
    dir.drop()
  }
})
