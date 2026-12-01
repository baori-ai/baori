import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse as parseYaml } from 'yaml'

import { workspaces } from './tooling/workspaces.js'

const root = join(import.meta.dirname, '..')
const example = 'examples/ask-the-handbook/agents'
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

interface Manifest {
  workspaces?: string[]
}

interface References {
  references: { path: string }[]
}

interface KnipWorkspace {
  entry?: string[]
  ignoreDependencies?: string[]
}

interface ModuleMap {
  modules: { slug: string; source_paths?: string[] }[]
}

/** package.json workspaces name the ask-the-handbook example, after the support-triage example. */
function check0(): void {
  const declared = (JSON.parse(read('package.json')) as Manifest).workspaces ?? []
  assert.ok(declared.includes(example), `${example} is not in the workspaces`)
  const after = declared.indexOf('examples/support-triage/agents')
  assert.equal(declared[after + 1], example, 'the example sits after lead-follow-up')
}

/** test/tooling/workspaces.ts lists the example in the same order as package.json. */
function check1(): void {
  const declared = (JSON.parse(read('package.json')) as Manifest).workspaces ?? []
  assert.ok(workspaces.includes(example), `${example} is not in workspaces.ts`)
  assert.deepEqual(workspaces, declared, 'workspaces.ts and package.json differ in order')
}

/** tsconfig.json references the ask-the-handbook example. */
function check2(): void {
  const config = JSON.parse(read('tsconfig.json')) as References
  const referenced = config.references.map((reference) => reference.path)
  assert.ok(referenced.includes(example), `${example} is not referenced`)
  assert.ok(existsSync(join(root, example, 'tsconfig.json')), `${example} has no tsconfig.json`)
}

/** knip.json has a workspace block for the example with the connector packages ignored. */
function check3(): void {
  const block = (JSON.parse(read('knip.json')) as { workspaces: Record<string, KnipWorkspace> })
    .workspaces[example]
  assert.ok(block !== undefined, `knip.json has no ${example} block`)
  assert.equal((block.entry ?? []).includes('app/fakes/*.ts'), true, 'knip lacks app/fakes')
  const ignored = block.ignoreDependencies ?? []
  for (const name of [
    '@baori/connector-sharepoint',
    '@baori/connector-slack',
    '@baori/model-anthropic',
  ]) {
    assert.equal(ignored.includes(name), true, `knip ignores no ${name}`)
  }
}

/** module-map.yml maps module ask-the-handbook to the example source path. */
function check4(): void {
  const { modules } = parseYaml(read('docs/instructions/rules/module-map.yml')) as ModuleMap
  const module = modules.find((one) => one.slug === 'ask-the-handbook')
  assert.ok(module !== undefined, 'the module map has no ask-the-handbook module')
  assert.deepEqual(module.source_paths, [example])
}

/** the stack README names the example in its table. */
function check5(): void {
  assert.match(read('docs/instructions/stack/README.md'), /`examples\/ask-the-handbook\/agents`/)
}

/** the ask-the-handbook module summary page exists and names the example. */
function check6(): void {
  const page = 'docs/modules/ask-the-handbook/index/summary.md'
  assert.ok(existsSync(join(root, page)), `${page} is missing`)
  assert.match(read(page), new RegExp(`\`ask-the-handbook\``))
}

// @obligation AC-27
void test('Ask the Handbook is wired like the other examples', () => {
  check0()
  check1()
  check2()
  check3()
  check4()
  check5()
  check6()
})
