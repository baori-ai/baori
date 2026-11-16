import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkPlan, type Plan, type Step } from '@baori/contract'

import { compileAgent, type CatalogCode } from '../src/index.js'
import { loadProject } from '../src/project/load-project.js'
import { refuses, rootOf } from './__fixtures__/compile.js'

const src = fileURLToPath(new URL('../src/', import.meta.url))
const repo = fileURLToPath(new URL('../../../', import.meta.url))
const compiled = (agent: string, extra: object = {}): Promise<Plan> =>
  compileAgent({ root: rootOf('modules'), agent, ...extra })
const stopped = (root: string, agent: string, code: CatalogCode): Promise<string> =>
  refuses(compileAgent({ root: rootOf(root), agent }), code)
const stepOf = (plan: Plan, id: string): Step | undefined =>
  plan.steps.find((step) => step.id === id)
const sourceFiles = (): string[] =>
  readdirSync(src, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))

const noApp = (root: string): string =>
  `There is no app/ folder in ${root}. Baori compiles an application from app/. ` +
  'Create app/ and move agents/ and tools/ under it, or compile from the project root.'

void test('AC-4: a root with no app/ is refused before its throwing config is imported', async () => {
  assert.equal(await stopped('no-app', 'old', 'no-app-folder'), noApp('no-app'))
})

void test('AC-4: a root where app is a file is refused with the same sentence', async () => {
  assert.equal(await stopped('app-file', 'old', 'no-app-folder'), noApp('app-file'))
})

const clash = (first: string, second: string): string =>
  `Two tools are named lookup: ${first} and ${second}. Tool names are unique across the ` +
  'application. Rename one class and its file together, then update agent.yaml and connections ' +
  'in baori.config.ts.'

void test('AC-5: a shared tool against a module tool is a clash naming both files', async () => {
  assert.equal(
    await stopped('modules-clash-shared', 'desk', 'tool-clash'),
    clash('app/support/tools/Lookup.ts', 'app/tools/Lookup.ts'),
  )
})

void test('AC-5: two modules with one tool name are a clash naming both files', async () => {
  assert.equal(
    await stopped('modules-clash', 'desk', 'tool-clash'),
    clash('app/finance/tools/Lookup.ts', 'app/support/tools/Lookup.ts'),
  )
})

void test('AC-5: two file names whose classes give one key are a clash', async () => {
  assert.equal(
    await stopped('modules-clash-classes', 'desk', 'tool-clash'),
    clash('app/finance/tools/FindThing.ts', 'app/support/tools/Lookup.ts'),
  )
})

void test('AC-6: two agents with one name stop the build, naming both files', async () => {
  assert.equal(
    await stopped('agent-clash', 'desk', 'agent-clash'),
    'Two agents are named desk: app/finance/agents/desk/agent.yaml and ' +
      'app/support/agents/desk/agent.yaml. Agent names are unique across the application. Rename ' +
      "one agent's folder and its class file together.",
  )
})

void test('AC-7: an agent too deep stops every agent in the project', async () => {
  assert.equal(
    await stopped('deep-agent', 'fine', 'misplaced-agent'),
    'app/a/b/agents/x/agent.yaml is not where Baori reads an agent. Move the agent folder to ' +
      'app/agents/<name>/ or app/<module>/agents/<name>/.',
  )
})

void test('AC-8: an agent in a module named after a kind folder is told the name is reserved', async () => {
  assert.equal(
    await stopped('reserved-module', 'x', 'reserved-module'),
    'app/schemas/agents/x/agent.yaml sits in app/schemas/, but schemas is reserved for code ' +
      'shared across modules. Pick another module name for it.',
  )
})

void test('AC-8: a tool in a module named after a kind folder is told the name is reserved', async () => {
  assert.equal(
    await stopped('reserved-tools', 'fine', 'reserved-module'),
    'app/events/tools/X.ts sits in app/events/, but events is reserved for code shared across ' +
      'modules. Pick another module name for it.',
  )
})

const noClass = (agent: string, file: string): string =>
  `The agent ${agent} has no class file app/agents/${agent}/${file}. Add it, named exactly like this.`

void test('AC-9: an agent with no class file is told the file to add', async () => {
  const message = await stopped('missing-class', 'empty', 'missing-class-file')
  assert.equal(message, noClass('empty', 'Empty.ts'))
})

void test('AC-9: a leftover agent.ts adds the rename advice', async () => {
  const message = await stopped('missing-class', 'leftover', 'missing-class-file')
  assert.equal(message, `${noClass('leftover', 'Leftover.ts')} Rename agent.ts to Leftover.ts.`)
})

void test('AC-9: a class file in the wrong letter case is refused on every disk', async () => {
  const message = await stopped('missing-class', 'refund', 'missing-class-file')
  assert.equal(message, noClass('refund', 'Refund.ts'))
})

void test('AC-9: the class VIPDesk under the agent name vipdesk is told to use Vipdesk.ts', async () => {
  const message = await stopped('missing-class', 'vipdesk', 'missing-class-file')
  assert.equal(message, noClass('vipdesk', 'Vipdesk.ts'))
})

void test('AC-10: agents in modules carry their module, directly after namespace', async () => {
  const desk = await compiled('desk')
  assert.equal(desk.module, 'support')
  assert.equal((await compiled('ledger')).module, 'finance')
  assert.deepEqual(Object.keys(desk).slice(0, 5), [
    'plan',
    'agent',
    'namespace',
    'module',
    'version',
  ])
})

void test('AC-10: an agent directly under app/agents has no module key and passes checkPlan', async () => {
  const solo = await compiled('solo')
  assert.ok(!('module' in solo))
  assert.ok(checkPlan(solo).ok)
})

void test('AC-10: a compiled plan with no module equals the plan the Go decoder test reads', async () => {
  const file = join(repo, 'runtime/internal/plan/testdata/no-module.json')
  const want = JSON.parse(readFileSync(file, 'utf8')) as unknown
  assert.equal(JSON.stringify(await compiled('solo'), null, 2), JSON.stringify(want, null, 2))
})

void test('AC-10: a kind folder is not read as a module and a folder without yaml is no agent', async () => {
  const project = await loadProject(rootOf('modules'))
  assert.equal(project.moduleOf('solo'), undefined)
  assert.equal(project.manifestFile('solo'), 'app/agents/solo/agent.yaml')
  assert.equal(project.classFile('solo'), 'app/agents/solo/Solo.ts')
  await refuses(
    Promise.resolve().then(() => project.manifest('notes')),
    'missing-manifest',
  )
})

void test('the tool index is keyed by class, ignoring deep files and files with no class', async () => {
  const { toolFiles } = await loadProject(rootOf('modules'))
  assert.deepEqual([...toolFiles].sort(), ['find-order', 'post-entry', 'unused'])
})

void test('INV-7: the same sources give the same bytes, with no absolute path', async () => {
  const first = JSON.stringify(await compiled('ledger'))
  assert.equal(JSON.stringify(await compiled('ledger')), first)
  assert.ok(!first.includes(repo))
})

void test('AC-11: the class files are found by the PascalCase of the agent name', async () => {
  assert.equal((await compiled('desk')).title, 'Desk')
  const project = await loadProject(rootOf('modules'))
  assert.equal(project.classFile('desk'), 'app/support/agents/desk/Desk.ts')
})

void test('AC-11: an exportName override wins and the module stays the folder of the agent', async () => {
  const plan = await compiled('desk', { exportName: 'FrontDesk' })
  assert.deepEqual([plan.title, plan.module], ['Front desk', 'support'])
})

void test('AC-11: a module override wins and the module stays the folder of the agent', async () => {
  const plan = await compiled('desk', { module: 'overrides/desk.ts', exportName: 'OtherDesk' })
  assert.deepEqual([plan.title, plan.module], ['Other desk', 'support'])
})

void test('AC-12: a shared step reaches the plans of both modules', async () => {
  for (const agent of ['desk', 'ledger']) {
    assert.equal(stepOf(await compiled(agent), 'text')?.kind, 'code')
  }
})

void test('AC-13: sub-agents of another module and of app/agents inline with no module', async () => {
  const plan = await compiled('ledger')
  for (const id of ['desk', 'solo']) {
    const step = stepOf(plan, id)
    assert.ok(step?.kind === 'agent')
    assert.ok(!('module' in step.plan))
  }
})

void test('AC-27: an undeclared tool names the real manifest path', async () => {
  const run = compiled('desk', { module: 'overrides/desk.ts', exportName: 'Stranger' })
  assert.match(await refuses(run, 'undeclared'), /but app\/support\/agents\/desk\/agent\.yaml does/)
})

void test('AC-27: an invalid manifest and a missing one name the app/ layout', async () => {
  const shop = rootOf('shop')
  const broken = compileAgent({ root: shop, agent: 'broken', module: 'flows/happy.ts' })
  assert.match(
    await refuses(broken, 'invalid-manifest'),
    /^app\/agents\/broken\/agent\.yaml is not/,
  )
  assert.equal(
    await refuses(compileAgent({ root: shop, agent: 'nobody' }), 'missing-manifest'),
    'The agent nobody has no agent.yaml. Add it at app/agents/nobody/agent.yaml or ' +
      'app/<module>/agents/nobody/agent.yaml. Baori reads nothing deeper.',
  )
})

void test('AC-27: no sentence in src/errors holds the old agent path', () => {
  for (const file of sourceFiles().filter((path) => path.includes('/errors/'))) {
    const text = readFileSync(file, 'utf8')
    assert.doesNotMatch(text, /(?<![\w/>])agents\/\$\{/, file)
    const lines = text.split('\n').filter((line) => line.includes('agent.ts'))
    assert.ok(
      lines.every((line) => line.includes('Rename agent.ts to')),
      file,
    )
  }
})

void test('AC-28: only load-project.ts imports project/layout.ts, and index.ts does not', () => {
  const layout = join(src, 'project/layout.ts')
  const importers = sourceFiles().filter((file) =>
    [...readFileSync(file, 'utf8').matchAll(/from '(\.[^']+)'/g)].some(
      ([, path = '']) => resolve(dirname(file), path.replace(/\.js$/, '.ts')) === layout,
    ),
  )
  assert.deepEqual(importers, [join(src, 'project/load-project.ts')])
})

void test('AC-26: the error catalog has an entry for each new code', () => {
  const catalog = readFileSync(join(repo, 'docs/modules/framework/error-catalog.md'), 'utf8')
  const codes = [
    'no-app-folder',
    'tool-clash',
    'agent-clash',
    'misplaced-agent',
    'reserved-module',
    'missing-class-file',
  ]
  assert.deepEqual(
    codes.filter((code) => !catalog.includes(`\`${code}\``)),
    [],
  )
})
