import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildProject } from '../src/cli/build/build-project.js'
import { main } from '../src/cli/main.js'
import { connectorFindings } from '../src/connector/index.js'
import { keep, type Kept } from './cli-support.js'
import { within } from './config-support.js'
import { filesOf, inCreated, lintProblems, pointAtSource, typeProblems } from './make/project.js'

async function ran(root: string, ...args: string[]): Promise<Kept> {
  const io = keep(root)
  assert.equal(await main(args, io), 0, io.errors.join('\n'))
  return io
}

async function refused(root: string, ...args: string[]): Promise<string> {
  const io = keep(root)
  assert.equal(await main(args, io), 1, `${args.join(' ')} was not refused`)
  return io.errors.join('\n')
}

const under = (root: string, folder: string): string[] =>
  filesOf(join(root, folder)).map((file) => `Wrote ${join(folder, file)}`)

const wrote = ({ lines }: Kept): string[] =>
  lines.filter((line) => line.startsWith('Wrote ')).sort()

const everyCommand: readonly (readonly string[])[] = [
  ['make:agent', 'RefundDesk'],
  ['make:step', 'TidyNote'],
  ['make:tool', 'LookupOrder'],
  ['make:approval', 'LargeRefund'],
  ['make:notification', 'RefundIssued'],
  ['make:event', 'ParcelArrived'],
  ['make:memory', 'CustomerNotes', '--subject', 'shop-owner'],
  ['make:knowledge', 'Policies'],
  ['make:skill', 'refund-replies'],
  ['make:connector', 'help-desk'],
  ['make:connector', 'crm', '--scope', 'acme'],
  ['make:channel', 'pager-line'],
  ['make:channel', 'fax', '--scope', 'acme'],
  ['make:eval', 'refund-desk'],
  ['make:package', 'text-steps'],
]

/** Every file the make commands write in a fresh project, with its text. */
const madeIn = (...before: readonly string[][]): Promise<Record<string, string>> =>
  inCreated(async (root) => {
    for (const args of before) await ran(root, ...args)
    const there = new Set(filesOf(root))
    for (const args of everyCommand) await ran(root, ...args)
    const files = filesOf(root).filter((file) => !there.has(file))
    return Object.fromEntries(files.map((file) => [file, readFileSync(join(root, file), 'utf8')]))
  })

void test('AC-127: make:channel writes a connector package that passes the suite, with one send tool marked write', () =>
  inCreated(async (root) => {
    const io = await ran(root, 'make:channel', 'pager-line')
    assert.deepEqual(wrote(io), under(root, 'connector-pager-line'))
    assert.equal(io.lines.at(-1), 'Next: npm test --prefix connector-pager-line')
    const folder = join(root, 'connector-pager-line')
    assert.deepEqual(await connectorFindings(folder), [])
    const { baori } = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
      baori: { tools: Record<string, { access: string }> }
    }
    assert.deepEqual(Object.keys(baori.tools), ['send-message'])
    assert.equal(baori.tools['send-message']?.access, 'write')
  }))

void test('AC-127: make:package writes a private package whose step works in a flow and whose own test passes', () =>
  inCreated(async (root) => {
    const io = await ran(root, 'make:package', 'text-steps', '--scope', 'acme')
    const folder = join(root, 'package-text-steps')
    assert.deepEqual(wrote(io), under(root, 'package-text-steps'))
    assert.ok(io.lines.includes('The package is private and nothing was published.'))
    assert.match(io.lines.at(-1) ?? '', /^Next: npm install --prefix package-text-steps/u)
    const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as object
    assert.deepEqual(
      { ...manifest, ...{ peerDependencies: undefined } },
      { ...manifest, name: '@acme/text-steps', private: true, peerDependencies: undefined },
    )
    assert.deepEqual((manifest as { engines?: object }).engines, { node: '>=26' })
    await ran(root, 'make:agent', 'NoteDesk')
    pointAtSource(root)
    const agent = join(root, 'app/agents/note-desk/NoteDesk.ts')
    const text = readFileSync(agent, 'utf8')
    writeFileSync(
      agent,
      text
        .replace("'../../steps/StartNoteDesk.js'", "'../../../package-text-steps/index.js'")
        .replaceAll('StartNoteDesk', 'TidyText')
        .replace('c.startNoteDesk', 'c.tidyText'),
    )
    assert.deepEqual(typeProblems(root), [])
    await buildProject(root)
    const env = Object.fromEntries(
      Object.entries(process.env).filter(
        ([key]) => key !== 'NODE_TEST_CONTEXT' && key !== 'NODE_V8_COVERAGE',
      ),
    )
    const said = execFileSync(process.execPath, ['--import', 'tsx', '--test'], { cwd: folder, env })
    assert.match(String(said), /pass 1\n/u)
  }))

void test('AC-127: what the four commands write lints, and the project still builds', () =>
  inCreated(async (root) => {
    await ran(root, 'make:channel', 'pager-line')
    await ran(root, 'make:package', 'text-steps')
    const skill = await ran(root, 'make:skill', 'refund-replies')
    assert.deepEqual(wrote(skill), ['Wrote app/skills/refund-replies/SKILL.md'])
    await ran(root, 'stub:publish')
    pointAtSource(root)
    const code = filesOf(root).filter((file) => /^(?:connector|package)-.*\.(?:js|ts)$/u.test(file))
    assert.equal(code.length, 7)
    assert.deepEqual(await lintProblems(root, code), [])
    assert.deepEqual(typeProblems(root), [])
    await buildProject(root)
  }))

void test('AC-127: every command writes the same files from published templates as from the built-in ones', async () => {
  const builtIn = await madeIn()
  assert.deepEqual(await madeIn(['stub:publish']), builtIn)
  for (const [file, text] of Object.entries(builtIn))
    assert.doesNotMatch(text, /\{\{/u, `${file} holds a word nobody filled in`)
})

void test('AC-127: an edited template is used, kept and named on a second run, and only --force replaces it', () =>
  inCreated(async (root) => {
    const first = await ran(root, 'stub:publish')
    assert.deepEqual(wrote(first), under(root, 'stubs'))
    const stub = join(root, 'stubs/step.ts.stub')
    const readme = join(root, 'stubs/package/README.md.stub')
    const original = readFileSync(stub, 'utf8')
    writeFileSync(stub, `// Our own header\n${original}`)
    writeFileSync(readme, '# {{name}} of our team\n')
    await ran(root, 'make:step', 'TidyNote')
    await ran(root, 'make:package', 'text-steps')
    assert.match(
      readFileSync(join(root, 'app/steps/TidyNote.ts'), 'utf8'),
      /^\/\/ Our own header\n/u,
    )
    assert.equal(
      readFileSync(join(root, 'package-text-steps/README.md'), 'utf8'),
      '# text-steps of our team\n',
    )
    const second = await ran(root, 'stub:publish')
    assert.deepEqual(second.lines.slice(0, -1), [
      'Kept stubs/step.ts.stub: you changed it. Only --force replaces it.',
      'Kept stubs/package/README.md.stub: you changed it. Only --force replaces it.',
    ])
    assert.match(readFileSync(stub, 'utf8'), /^\/\/ Our own header\n/u)
    const forced = await ran(root, 'stub:publish', '--force')
    assert.equal(forced.lines[0], 'Replaced stubs/step.ts.stub')
    assert.equal(readFileSync(stub, 'utf8'), original)
  }))

void test('AC-127: a taken folder, a bad name, a bad flag and a template word nobody knows are refused with nothing written', () =>
  inCreated(async (root) => {
    await ran(root, 'stub:publish')
    writeFileSync(join(root, 'stubs/skill.md.stub'), '{{owner}}')
    mkdirSync(join(root, 'connector-taken'))
    mkdirSync(join(root, 'package-taken'))
    const before = filesOf(root)
    const cases: readonly (readonly [string[], RegExp])[] = [
      [['make:channel', 'taken'], /^The folder connector-taken is already here/u],
      [['make:package', 'taken'], /^The folder package-taken is already here/u],
      [['make:channel', 'Pager'], /^"Pager" cannot be the name/u],
      [['make:package', '../out'], /cannot be the name/u],
      [['make:package', 'one', 'two'], /takes one name/u],
      [['make:package', 'one', '--scope', '@Acme'], /--scope takes an npm scope/u],
      [['make:channel', 'one', '--from', 'x'], /takes a name and --scope only/u],
      [['make:skill'], /^An empty name cannot be the name/u],
      [['make:skill', 'one', 'two'], /takes one name/u],
      [['make:skill', 'one', '--module', '../out'], /--module takes a name in kebab-case/u],
      [['make:skill', 'one', '--force'], /takes a name and --module only/u],
      [
        ['make:skill', 'refund-replies'],
        /stubs\/skill\.md\.stub holds \{\{owner\}\}.*\{\{title\}\}/u,
      ],
      [['stub:publish', '--all'], /takes --force only/u],
    ]
    for (const [args, said] of cases) assert.match(await refused(root, ...args), said)
    assert.deepEqual(filesOf(root), before)
  }))

void test('AC-127: stub:publish writes neither outside a project nor through a link that leaves it', async () => {
  await within({}, async (root) => {
    assert.match(await refused(root, 'stub:publish'), /holds no baori\.config\.ts/u)
    assert.deepEqual(filesOf(root), [])
  })
  await inCreated(async (root) => {
    symlinkSync(tmpdir(), join(root, 'stubs'))
    assert.match(await refused(root, 'stub:publish', '--force'), /outside this project/u)
    rmSync(join(root, 'stubs'))
  })
})
