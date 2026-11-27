import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { pascalCase } from '../packages/baori/src/names.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const scripts = '.paqad/scripts/rules/baori/'
const read = (path: string): string => readFileSync(join(root, path), 'utf8')
const layoutFile = read('packages/baori/src/project/layout.ts')

/** The quoted names of the list that the pattern's group holds. */
const listIn = (text: string, pattern: RegExp): string[] => {
  const body = pattern.exec(text)?.[1] ?? ''
  return [...body.matchAll(/'([^']+)'/g)].map(([, name = '']) => name)
}

const BASES = /const BASES = \[([^\]]*)\]/
const KINDS = /const KINDS = new Set\(\[([^\]]*)\]\)/
const LAYOUT_KINDS = /const kindFolders = \[([^\]]*)\]/

const kinds = (): string[] => listIn(layoutFile, LAYOUT_KINDS)
const bases = (): string[] =>
  listIn(read(`${scripts}naming-grammar/001-no-class-suffix.mjs`), BASES)

const KEPT = ['Memory', 'Knowledge']

void test('AC-24: rule 004 holds the base classes of the naming rule and the two kept kinds', () => {
  assert.ok(bases().length > 0)
  assert.deepEqual(listIn(read(`${scripts}code-shape/004-code-under-app.mjs`), BASES), [
    ...bases(),
    ...KEPT,
  ])
})

void test('AC-24: rule 005 holds all fourteen kind folders of project/layout.ts', () => {
  assert.equal(kinds().length, 14)
  assert.deepEqual(listIn(read(`${scripts}code-shape/005-cross-module-import.mjs`), KINDS), kinds())
})

void test('AC-24: a copy that differs by one name is seen as different', () => {
  const changed = read(`${scripts}code-shape/005-cross-module-import.mjs`).replace('fakes', 'mocks')
  assert.notDeepEqual(listIn(changed, KINDS), kinds())
})

interface Finding {
  readonly file: string
  readonly severity: string
  readonly message: string
}

const findingsOf = (script: string, projectRoot: string, files: string[]): Finding[] => {
  const input = JSON.stringify({ projectRoot, files })
  const output = execFileSync('node', [join(root, scripts, script)], { input, encoding: 'utf8' })
  return (JSON.parse(output) as { findings: Finding[] }).findings
}

const filesIn = (folder: string): string[] =>
  readdirSync(folder, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(folder, join(entry.parentPath, entry.name)))

const fixtures = (script: string, side: string): string =>
  join(root, scripts, script, '__fixtures__', side)

const runFixtures = (script: string, side: string): Finding[] => {
  const folder = fixtures(script, side)
  return findingsOf(`${script}.mjs`, folder, filesIn(folder))
}

const flaggedBy = (script: string): string[] =>
  [...new Set(runFixtures(script, 'fail').map((finding) => finding.file))].sort()

const CODE_RULE = 'code-shape/004-code-under-app'
const IMPORT_RULE = 'code-shape/005-cross-module-import'
const EXPORT_RULE = 'typescript/002-named-exports'
const TEST_RULE = 'testing/003-test-location'

void test('AC-17: rule 004 flags a class at the root, a kept kind at the root and a same-named class not from Baori', () => {
  assert.deepEqual(flaggedBy(CODE_RULE), [
    'knowledge/Policies.ts',
    'lib/Lookup.ts',
    'memory/CustomerNotes.ts',
    'tools/LookupOrder.ts',
  ])
})

void test('AC-17: rule 004 passes app, packages, runtime and fixtures', () => {
  assert.deepEqual(runFixtures(CODE_RULE, 'pass'), [])
})

void test('AC-18: rule 005 warns at low severity and names the move to the shared folder', () => {
  const findings = runFixtures(IMPORT_RULE, 'fail')
  assert.equal(findings.length, 2)
  assert.ok(findings.every(({ severity }) => severity === 'low'))
  assert.ok(findings.some(({ message }) => message.includes('app/schemas/')))
  assert.ok(findings.some(({ message }) => message.includes('changes its plan bytes')))
})

void test('AC-18: rule 005 finds nothing on a shared folder or inside one module', () => {
  assert.deepEqual(runFixtures(IMPORT_RULE, 'pass'), [])
})

void test('AC-19: only the class file named after its agent folder may default-export', () => {
  const flagged = flaggedBy(EXPORT_RULE)
  assert.ok(flagged.includes('agents/refund/Helper.ts'))
  assert.ok(flagged.includes('agents/refund/agent.ts'))
  assert.deepEqual(runFixtures(EXPORT_RULE, 'pass'), [])
})

void test('FR-40: rule RL-c244 agrees with the compiler on the class file of an agent', () => {
  const folders = ['refund', 'fraud-check', 'vipdesk', 'order_status', 'a.b', 'lookupOrder', 'x-1y']
  const project = mkdtempSync(join(tmpdir(), 'pascal-case-'))
  try {
    const files = folders.map((folder) => {
      mkdirSync(join(project, 'agents', folder), { recursive: true })
      const file = `agents/${folder}/${pascalCase(folder)}.ts`
      writeFileSync(join(project, file), 'export default class Named {}\n')
      return file
    })
    assert.deepEqual(findingsOf(`${EXPORT_RULE}.mjs`, root, []), [])
    assert.deepEqual(findingsOf(`${EXPORT_RULE}.mjs`, project, files), [])
  } finally {
    rmSync(project, { recursive: true })
  }
})

void test('AC-20: framework tests stay in test/ and application tests in agents/tests/', () => {
  const flagged = flaggedBy(TEST_RULE)
  assert.ok(flagged.includes('packages/core/tests/plan.test.ts'))
  assert.ok(flagged.includes('examples/shop/test/cart.test.ts'))
  assert.ok(flagged.includes('examples/shop/tests/cart.test.ts'))
  const passing = filesIn(fixtures(TEST_RULE, 'pass'))
  assert.ok(passing.includes('packages/core/test/plan.test.ts'))
  assert.ok(passing.includes('examples/shop/agents/tests/support/cart.test.ts'))
  assert.deepEqual(findingsOf(`${TEST_RULE}.mjs`, root, ['test/x.test.ts']), [])
  assert.deepEqual(runFixtures(TEST_RULE, 'pass'), [])
})

void test('AC-23: rule 004 has no finding on the moved example', () => {
  const folder = join(root, 'examples/acme-shop/agents')
  const files = filesIn(folder)
    .filter((file) => !file.startsWith('node_modules/'))
    .map((file) => `examples/acme-shop/agents/${file}`)
  assert.deepEqual(findingsOf(`${CODE_RULE}.mjs`, root, files), [])
})
