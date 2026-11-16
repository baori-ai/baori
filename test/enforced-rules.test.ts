import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { ESLint } from 'eslint'

const root = join(import.meta.dirname, '..')
const read = (file: string): string => readFileSync(join(root, file), 'utf8')

const enforced = [
  'baori/contract/005-ajv-strict-mode',
  'baori/contract/006-ajv-all-errors',
  'baori/contract/007-format-list',
  'baori/contract/008-formats-fast-mode',
  'baori/framework-surface/003-yaml-parse-try',
  'baori/framework-surface/004-yaml-version',
  'baori/framework-surface/005-zod-peer-range',
  'baori/framework-surface/006-types-node-major',
  'baori/typescript/008-explicit-types',
  'baori/typescript/009-typecheck-coverage',
  'baori/typescript/010-react-hooks-view',
  'baori/typescript/012-knip-bounds',
  'baori/typescript/013-project-service',
  'baori/typescript/015-yaml-log-level',
  'project/standard-schema/004-meta-not-describe',
  'react/accessibility/001-axe-runonly-tags',
  'react/components/006-root-error-handlers',
  'react/dependencies/003-dagre-bundled-types',
  'react/dependencies/005-vite-default-target',
]

const heldScripts = (dir: string): string[] =>
  readdirSync(join(root, dir), { withFileTypes: true }).flatMap((entry) => {
    if (entry.name === '__fixtures__') return []
    const path = `${dir}/${entry.name}`
    if (entry.isDirectory()) return heldScripts(path)
    return entry.name.endsWith('.mjs') ? [path.replace('.paqad/scripts/rules-held/', '')] : []
  })

void test('AC-2: AC-25: each enforced script sits under rules/ with its fixtures and is in the map', () => {
  const map = read('docs/instructions/rules/rule-script-map.yml')
  for (const script of enforced) {
    const path = `.paqad/scripts/rules/${script}`
    assert.ok(existsSync(join(root, `${path}.mjs`)), script)
    assert.ok(existsSync(join(root, path, '__fixtures__')), script)
    assert.ok(map.includes(`path: ${path}.mjs`), script)
  }
})

void test('AC-2: AC-23 held: rules-held keeps the three Playwright scripts and the axe incomplete script, which axe cannot meet yet', () => {
  assert.deepEqual(heldScripts('.paqad/scripts/rules-held').sort(), [
    'baori/testing/007-locator-actions.mjs',
    'baori/testing/008-no-wait-for-selector.mjs',
    'baori/testing/009-locator-evaluate.mjs',
    'react/accessibility/002-axe-incomplete-results.mjs',
  ])
})

void test('AC-14: typed linting uses the project service and the lint tsconfig is gone', async () => {
  assert.equal(existsSync(join(root, 'tsconfig.eslint.json')), false)
  const config = (await new ESLint({ cwd: root }).calculateConfigForFile(
    'test/tooling.test.ts',
  )) as {
    languageOptions: { parserOptions: { projectService?: unknown; project?: unknown } }
  }
  assert.notEqual(config.languageOptions.parserOptions.projectService, undefined)
  assert.equal(config.languageOptions.parserOptions.project, undefined)
})

void test('AC-15: packages/view is linted with the react-hooks rules and nothing else is', async () => {
  const eslint = new ESLint({ cwd: root })
  const view = (await eslint.calculateConfigForFile('packages/view/src/main.tsx')) as {
    rules: Record<string, unknown>
  }
  const sdk = (await eslint.calculateConfigForFile('packages/baori/src/index.ts')) as {
    rules: Record<string, unknown>
  }
  assert.ok('react-hooks/rules-of-hooks' in view.rules)
  assert.ok('react-hooks/exhaustive-deps' in view.rules)
  assert.equal('react-hooks/rules-of-hooks' in sdk.rules, false)
})

void test('AC-16: knip bounds the root workspace and skips only the unused types of the generated types file', () => {
  const knip = JSON.parse(read('knip.json')) as {
    ignoreIssues: Record<string, string[]>
    workspaces: Record<string, { project?: string[] }>
  }
  assert.equal('ignore' in knip, false)
  assert.deepEqual(knip.ignoreIssues, { 'packages/contract/src/types.ts': ['types'] })
  assert.equal(knip.workspaces['.']?.project?.includes('!test/__fixtures__/**'), true)
})

void test('AC-24: every gate the branch keeps green is a root script', () => {
  const { scripts } = JSON.parse(read('package.json')) as { scripts: Record<string, string> }
  for (const gate of ['build', 'test', 'test:go', 'lint', 'format:check', 'typecheck', 'rules']) {
    assert.equal(typeof scripts[gate], 'string', gate)
  }
  assert.equal(scripts.typecheck, 'tsc -b')
})
