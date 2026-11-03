import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')
const tools = ['eslint', '@eslint/js', 'typescript-eslint', 'prettier', 'knip', 'jscpd', 'lefthook']
const workspaces = ['packages/contract', 'packages/baori', 'packages/view', 'examples/acme-shop']

interface Manifest {
  devDependencies: Record<string, string>
  scripts: Record<string, string>
}

const manifest = (): Manifest => JSON.parse(read('package.json')) as Manifest

void test('AC-1: every lint and format tool is a root dev dependency and resolves from node_modules', () => {
  const declared = manifest().devDependencies
  for (const tool of tools) {
    assert.ok(tool in declared, `${tool} is not in the root devDependencies`)
    assert.ok(
      existsSync(join(root, 'node_modules', tool, 'package.json')),
      `${tool} is not installed`,
    )
  }
})

void test('AC-2: each tool has one root config, no workspace overrides it, and ESLint loads it', () => {
  const configs = [
    'eslint.config.js',
    '.prettierrc.json',
    'knip.json',
    '.jscpd.json',
    'lefthook.yml',
  ]
  for (const config of configs) assert.ok(existsSync(join(root, config)), `${config} is missing`)
  for (const workspace of workspaces) {
    for (const config of ['eslint.config.js', '.prettierrc.json', '.prettierrc', 'knip.json']) {
      assert.equal(existsSync(join(root, workspace, config)), false, `${workspace} has ${config}`)
    }
  }
  const scripts = manifest().scripts
  for (const name of ['lint', 'format:check', 'knip', 'duplicates']) {
    assert.ok(name in scripts, `the ${name} script is missing`)
  }
  const eslint = join(root, 'node_modules', '.bin', 'eslint')
  const printed = execFileSync(eslint, ['--print-config', 'packages/contract/src/index.ts'], {
    cwd: root,
    encoding: 'utf8',
  })
  assert.match(printed, /strict-boolean-expressions/)
})

void test('AC-3: Prettier uses no semicolons, single quotes, trailing commas and width 100', () => {
  const config: unknown = JSON.parse(read('.prettierrc.json'))
  assert.deepEqual(config, {
    semi: false,
    singleQuote: true,
    trailingComma: 'all',
    printWidth: 100,
  })
})

void test('AC-4: the Go lint config enables the rules linters and go.mod gains no dependency', () => {
  const config = read('runtime/.golangci.yml')
  assert.match(config, /^version: "2"$/m)
  const linters = ['depguard', 'forbidigo', 'gocyclo', 'funlen', 'gosec', 'errorlint', 'lll']
  for (const linter of linters) assert.match(config, new RegExp(`^\\s+- ${linter}$`, 'm'))
  assert.match(config, /list-mode: strict/)
  const goMod = read('runtime/go.mod')
  assert.doesNotMatch(goMod, /^\s*(require|tool)\b/m)
})

void test('AC-5: the pre-commit hook checks only staged files and leaves the paqad hooks alone', () => {
  const hooks = read('lefthook.yml')
  assert.match(hooks, /^pre-commit:$/m)
  assert.match(hooks, /prettier --check \{staged_files\}/)
  assert.match(hooks, /eslint --no-warn-ignored \{staged_files\}/)
  assert.match(hooks, /gofumpt -l \{staged_files\}/)
  assert.doesNotMatch(hooks, /^(commit-msg|pre-push):/m)
  assert.doesNotMatch(hooks, /\{all_files\}/)
})

void test('AC-6: the existing contract tests still pass', () => {
  const tsx = join(root, 'node_modules', '.bin', 'tsx')
  const output = execFileSync(tsx, ['--test', 'test/examples.test.ts'], {
    cwd: join(root, 'packages/contract'),
    encoding: 'utf8',
    env: { ...process.env, NODE_TEST_CONTEXT: undefined },
  })
  assert.match(output, /# fail 0|ℹ fail 0/)
})

void test('the build covers only the workspaces that have source', () => {
  assert.equal(manifest().scripts.build, 'npm run build --workspace packages/contract')
})

void test('test:tap runs the whole test suite with the TAP reporter paqad reads', () => {
  assert.equal(manifest().scripts['test:tap'], 'NODE_OPTIONS=--test-reporter=tap npm test')
  assert.match(read('.paqad/project-profile.yaml'), /^ {2}test: npm run test:tap$/m)
})
