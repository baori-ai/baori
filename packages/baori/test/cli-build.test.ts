import assert from 'node:assert/strict'
import {
  lstatSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { ensureIgnored } from '../src/cli/build/gitignore.js'
import { main } from '../src/cli/main.js'
import { loadProject } from '../src/project/load-project.js'
import { rootOf } from './__fixtures__/compile.js'
import { copyOf, keep } from './cli-support.js'

const plansIn = (root: string): string => join(root, '.baori', 'plans')
const planNames = (root: string): string[] => readdirSync(plansIn(root)).sort()
const yamlOfAlpha = (root: string): string => join(root, 'app/agents/alpha/agent.yaml')

async function inCopy(body: (root: string) => Promise<void>): Promise<void> {
  const copy = copyOf('cli-shop')
  try {
    await body(copy.root)
  } finally {
    copy.drop()
  }
}

void test('Project lists its agents sorted', async () => {
  const project = await loadProject(rootOf('cli-shop'))
  assert.deepEqual(project.agents, ['alpha', 'beta'])
})

void test('AC-18: a build writes one plan per agent, and a second is byte-identical', () =>
  inCopy(async (root) => {
    const io = keep(root)
    assert.equal(await main(['build'], io), 0)
    assert.deepEqual(planNames(root), ['alpha.json', 'beta.json'])
    assert.deepEqual(io.lines, [
      'alpha: no module, 2 steps, 0 warnings',
      'beta: module support, 1 step, 0 warnings',
    ])
    const first = readFileSync(join(plansIn(root), 'alpha.json'), 'utf8')
    assert.ok(!first.includes(root), 'no absolute path enters a plan')
    assert.equal(await main(['build'], keep(root)), 0)
    assert.equal(readFileSync(join(plansIn(root), 'alpha.json'), 'utf8'), first)
  }))

void test('AC-19: a folder with no app/ exits 1 with the existing sentence, with and without --json', async () => {
  const empty = mkdtempSync(join(tmpdir(), 'baori-empty-'))
  for (const args of [['build'], ['build', '--json']]) {
    const io = keep(empty)
    assert.equal(await main(args, io), 1)
    assert.match(String(io.errors[0]), /^There is no app\/ folder in baori-empty-/)
    assert.deepEqual(io.lines, [])
  }
  assert.deepEqual(readdirSync(empty), [])
  rmSync(empty, { recursive: true, force: true })
})

void test('AC-20: one bad agent stops with its own sentence and every plan stays untouched', () =>
  inCopy(async (root) => {
    assert.equal(await main(['build'], keep(root)), 0)
    const before = readFileSync(join(plansIn(root), 'beta.json'), 'utf8')
    writeFileSync(
      yamlOfAlpha(root),
      'name: alpha\nversion: 1.0.0\njob: Broken.\nrisk: low\ntools:\n  prints: read\n',
    )
    const io = keep(root)
    assert.equal(await main(['build'], io), 1)
    assert.match(
      String(io.errors[0]),
      /^BigRead is used as big-read, but .*agent\.yaml does not declare it\./,
    )
    assert.equal(readFileSync(join(plansIn(root), 'beta.json'), 'utf8'), before)
    assert.deepEqual(planNames(root), ['alpha.json', 'beta.json'])
  }))

void test('AC-20: a full build removes a stale plan, and --agent leaves the others in place', () =>
  inCopy(async (root) => {
    assert.equal(await main(['build'], keep(root)), 0)
    writeFileSync(join(plansIn(root), 'gone.json'), '{}')
    writeFileSync(join(plansIn(root), 'notes.txt'), 'kept')
    mkdirSync(join(plansIn(root), 'folder.json'))
    assert.equal(await main(['build', '--agent', 'beta'], keep(root)), 0)
    assert.ok(planNames(root).includes('gone.json'))
    assert.equal(await main(['build'], keep(root)), 0)
    assert.deepEqual(planNames(root), ['alpha.json', 'beta.json', 'folder.json', 'notes.txt'])
  }))

void test('AC-20: an unknown --agent gets the existing sentence before any path is built', () =>
  inCopy(async (root) => {
    const io = keep(root)
    assert.equal(await main(['build', '--agent', '../../etc'], io), 1)
    assert.match(String(io.errors[0]), /\.\.\/\.\.\/etc/)
    assert.deepEqual(readdirSync(root).includes('.baori'), false)
  }))

void test('FR-8: a symbolic link in the folder is replaced or removed and never followed', () =>
  inCopy(async (root) => {
    assert.equal(await main(['build'], keep(root)), 0)
    const outside = mkdtempSync(join(tmpdir(), 'baori-outside-'))
    const target = join(outside, 'target.json')
    writeFileSync(target, 'safe')
    rmSync(join(plansIn(root), 'alpha.json'))
    symlinkSync(target, join(plansIn(root), 'alpha.json'))
    symlinkSync(target, join(plansIn(root), 'stale.json'))
    assert.equal(await main(['build'], keep(root)), 0)
    assert.equal(readFileSync(target, 'utf8'), 'safe')
    assert.ok(!lstatSync(join(plansIn(root), 'alpha.json')).isSymbolicLink())
    assert.ok(!planNames(root).includes('stale.json'))
    rmSync(outside, { recursive: true, force: true })
  }))

void test('FR-8: a plans folder that is a symbolic link is refused and nothing is written through it', () =>
  inCopy(async (root) => {
    const outside = mkdtempSync(join(tmpdir(), 'baori-outside-'))
    mkdirSync(join(root, '.baori'))
    symlinkSync(outside, plansIn(root))
    const io = keep(root)
    assert.equal(await main(['build'], io), 1)
    assert.match(String(io.errors.at(-1)), /\.baori\/plans is a symbolic link/)
    assert.deepEqual(readdirSync(outside), [])
    rmSync(outside, { recursive: true, force: true })
  }))

void test('AC-21: --json prints one object of the agreed shape', () =>
  inCopy(async (root) => {
    const io = keep(root)
    assert.equal(await main(['build', '--json'], io), 0)
    assert.equal(io.lines.length, 1)
    assert.deepEqual(JSON.parse(String(io.lines[0])), {
      agents: [
        { name: 'alpha', module: null, steps: 2, warnings: [], plan: '.baori/plans/alpha.json' },
        { name: 'beta', module: 'support', steps: 1, warnings: [], plan: '.baori/plans/beta.json' },
      ],
      entryWarnings: [],
    })
  }))

void test('a project with no agent stops with a sentence that says the fix', () =>
  inCopy(async (root) => {
    rmSync(join(root, 'app/agents'), { recursive: true })
    rmSync(join(root, 'app/support'), { recursive: true })
    const io = keep(root)
    assert.equal(await main(['build'], io), 1)
    assert.match(String(io.errors[0]), /^There is no agent under app\/ in tmp-/)
  }))

const keeps =
  '!.baori/pinned/\n!.baori/frozen.json\n!.baori/attacks-seen.json\n!.baori/last-release.json\n!.baori/set-aside\n!.baori/config/\n!.baori/erased.json\n'

const gitignoreCases: readonly [string, string | undefined, string][] = [
  ['no file', undefined, `.baori/*\n${keeps}storage/\n`],
  ['no final newline', 'dist/', `dist/\n.baori/*\n${keeps}storage/\n`],
  ['already .baori/*', '.baori/*\n!.baori/pinned/\n', `.baori/*\n${keeps}storage/\n`],
  ['already .baori', '.baori\n', '.baori\nstorage/\n'],
  ['already .baori/', 'x\n.baori/\n', 'x\n.baori/\nstorage/\n'],
]

for (const [name, before, after] of gitignoreCases) {
  // @obligation AC-12
  void test(`AC-22: .gitignore with ${name} ends listing .baori once`, () => {
    const folder = mkdtempSync(join(tmpdir(), 'baori-ignore-'))
    if (before !== undefined) writeFileSync(join(folder, '.gitignore'), before)
    ensureIgnored(folder)
    ensureIgnored(folder)
    assert.equal(readFileSync(join(folder, '.gitignore'), 'utf8'), after)
    rmSync(folder, { recursive: true, force: true })
  })
}

void test('a .gitignore that cannot be read stops the build with what the system said', () => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-ignore-'))
  mkdirSync(join(folder, '.gitignore'))
  assert.throws(() => {
    ensureIgnored(folder)
  }, /EISDIR/)
  rmSync(folder, { recursive: true, force: true })
})

void test('AC-23: an unused tool, step and agent each warn with the file, and the build still passes', () =>
  inCopy(async (root) => {
    writeFileSync(
      yamlOfAlpha(root),
      [
        readFileSync(yamlOfAlpha(root), 'utf8').trimEnd(),
        '  unused-tool: read',
        'steps:',
        '  unused-step: cheap',
        'agents: [unused-agent@1.0.0]',
        'models:',
        '  cheap: anthropic:claude-haiku-4-5',
        '',
      ].join('\n'),
    )
    const file = 'app/agents/alpha/agent.yaml'
    const words = (name: string, section: string): string =>
      `${file} declares ${name} under ${section}:, and the alpha plan never uses it. Use it in the flow, or remove it.`
    const expected = [
      words('unused-tool', 'tools'),
      words('unused-step', 'steps'),
      words('unused-agent', 'agents'),
    ]
    const io = keep(root)
    assert.equal(await main(['build'], io), 0)
    assert.deepEqual(
      io.lines.filter((line) => line.startsWith('warning: ')),
      expected.map((message) => `warning: ${file}: ${message}`),
    )
    assert.equal(io.lines[0], 'alpha: no module, 2 steps, 3 warnings')
    const json = keep(root)
    assert.equal(await main(['build', '--json'], json), 0)
    const parsed = JSON.parse(String(json.lines[0])) as {
      agents: { warnings: { file: string; message: string }[] }[]
    }
    assert.deepEqual(
      parsed.agents[0]?.warnings,
      expected.map((message) => ({ file, message })),
    )
  }))

void test('compileWithWarnings counts a tool of an inlined sub-agent as used', async () => {
  const root = rootOf('worker-shop')
  const { warnings } = await compileWithWarnings({ root, agent: 'shop' })
  assert.ok(warnings.every(({ message }) => !message.includes('under agents:')))
})
