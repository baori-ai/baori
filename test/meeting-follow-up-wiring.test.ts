import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse as parseYaml } from 'yaml'

import { workspaces } from './tooling/workspaces.js'

const root = join(import.meta.dirname, '..')
const example = 'examples/meeting-follow-up/agents'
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

// @obligation AC-7
void test('AC-7: package.json workspaces name the meeting-follow-up example, in the lead-follow-up position', () => {
  const declared = (JSON.parse(read('package.json')) as Manifest).workspaces ?? []
  assert.ok(declared.includes(example), `${example} is not in the workspaces`)
  const after = declared.indexOf('examples/lead-follow-up/agents')
  assert.equal(declared[after + 1], example, 'the example sits after lead-follow-up')
})

// @obligation AC-7
void test('AC-7: test/tooling/workspaces.ts lists the example in the same order as package.json', () => {
  const declared = (JSON.parse(read('package.json')) as Manifest).workspaces ?? []
  assert.ok(workspaces.includes(example), `${example} is not in workspaces.ts`)
  assert.deepEqual(workspaces, declared, 'workspaces.ts and package.json differ in order')
})

// @obligation AC-7
void test('AC-7: tsconfig.json references the meeting-follow-up example', () => {
  const config = JSON.parse(read('tsconfig.json')) as References
  const referenced = config.references.map((reference) => reference.path)
  assert.ok(referenced.includes(example), `${example} is not referenced`)
  assert.ok(existsSync(join(root, example, 'tsconfig.json')), `${example} has no tsconfig.json`)
})

// @obligation AC-7
void test('AC-7: knip.json has a workspace block for the example with the connector packages ignored', () => {
  const block = (JSON.parse(read('knip.json')) as { workspaces: Record<string, KnipWorkspace> })
    .workspaces[example]
  assert.ok(block !== undefined, `knip.json has no ${example} block`)
  assert.equal((block.entry ?? []).includes('app/*/slots/*.ts'), true, 'knip lacks app/*/slots')
  const ignored = block.ignoreDependencies ?? []
  for (const name of [
    '@baori/connector-microsoft-365',
    '@baori/connector-teams',
    '@baori/model-anthropic',
  ]) {
    assert.equal(ignored.includes(name), true, `knip ignores no ${name}`)
  }
})

// @obligation AC-7
void test('AC-7: module-map.yml maps module meeting-follow-up to the example source path', () => {
  const { modules } = parseYaml(read('docs/instructions/rules/module-map.yml')) as ModuleMap
  const module = modules.find((one) => one.slug === 'meeting-follow-up')
  assert.ok(module !== undefined, 'the module map has no meeting-follow-up module')
  assert.deepEqual(module.source_paths, [example])
})

// @obligation AC-7
void test('AC-7: the stack README names the example in its table', () => {
  assert.match(read('docs/instructions/stack/README.md'), /`examples\/meeting-follow-up\/agents`/)
})

// @obligation AC-7
void test('AC-7: the meeting-follow-up module summary page exists and names the example', () => {
  const page = 'docs/modules/meeting-follow-up/index/summary.md'
  assert.ok(existsSync(join(root, page)), `${page} is missing`)
  assert.match(read(page), new RegExp(`\`meeting-follow-up\``))
})
