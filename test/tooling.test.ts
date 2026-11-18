import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { ESLint } from 'eslint'
import { getFileInfo } from 'prettier'
import { parse as parseYaml } from 'yaml'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')
const tools = ['eslint', '@eslint/js', 'typescript-eslint', 'prettier', 'knip', 'jscpd', 'lefthook']
const workspaces = [
  'packages/contract',
  'packages/baori',
  ...'airtable calendly confluence email github gohighlevel google-drive google-workspace hubspot intercom jira linear mailchimp microsoft-365 mollie mysql notion perspective postgres s3 sharepoint shopify slack stripe teams telegram twilio whatsapp woocommerce zendesk'
    .split(' ')
    .map((name) => `packages/connector-${name}`),
  'packages/memory-postgres',
  'packages/knowledge-postgres',
  'packages/model-anthropic',
  'packages/model-compatible',
  'packages/model-local',
  'packages/model-openai',
  'packages/view',
  ...['acme-shop', 'lead-follow-up', 'support-triage'].map((name) => `examples/${name}`),
]

interface Manifest {
  devDependencies: Record<string, string>
  scripts: Record<string, string>
  workspaces?: string[]
  engines?: { node?: string }
}

interface References {
  references: { path: string }[]
}

const bin = (name: string): string => join(root, 'node_modules', '.bin', name)

const exits = (command: string, args: string[]): void => {
  const result = spawnSync(command, args, { cwd: root, encoding: 'utf8' })
  assert.equal(
    result.status,
    0,
    `${command} ${args.join(' ')} failed:\n${result.stdout}${result.stderr}`,
  )
}

const manifest = (path = 'package.json'): Manifest => JSON.parse(read(path)) as Manifest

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

interface GoLint {
  readonly version: string
  readonly linters: { readonly enable: readonly string[] }
}

// The Go lint config is read as YAML, so the quotes Prettier picks for a string do not matter.
void test('AC-4: the Go lint config enables the rules linters and go.mod requires only the two ruled store drivers', () => {
  const text = read('runtime/.golangci.yml')
  const config = parseYaml(text) as GoLint
  assert.equal(config.version, '2')
  const linters = ['depguard', 'forbidigo', 'gocyclo', 'funlen', 'gosec', 'errorlint', 'lll']
  for (const linter of linters) assert.ok(config.linters.enable.includes(linter), linter)
  assert.match(text, /list-mode: strict/)
  const goMod = read('runtime/go.mod')
  assert.doesNotMatch(goMod, /^\s*tool\b/m)
  const direct = [...goMod.matchAll(/^\t(\S+) v\S+$/gm)].map(([, path]) => path)
  const ruled = 'github.com/go-sql-driver/mysql github.com/jackc/pgx/v5 modernc.org/sqlite'
  assert.deepEqual(direct, ruled.split(' '))
})

void test('AC-5: pre-commit checks only staged files, commit-msg stays paqad, pre-push runs both checks', () => {
  const hooks = read('lefthook.yml')
  assert.match(hooks, /^pre-commit:$/m)
  assert.match(hooks, /prettier --check \{staged_files\}/)
  assert.match(hooks, /eslint --no-warn-ignored \{staged_files\}/)
  assert.match(hooks, /gofumpt -l \{staged_files\}/)
  assert.doesNotMatch(hooks, /^commit-msg:/m)
  assert.doesNotMatch(hooks, /\{all_files\}/)
  const prePush = /^pre-push:\n((?:[ \t].*\n?)*)/m.exec(hooks)?.[1] ?? ''
  const runs = prePush.split('\n').filter((line) => /^\s+run:/.test(line))
  assert.ok(
    runs.some((run) => run.includes('npm run rules')),
    'a pre-push job runs npm run rules',
  )
  assert.ok(
    runs.some((run) => run.includes('paqad-ai git-workflow check-push')),
    'a pre-push job runs paqad-ai git-workflow check-push',
  )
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

void test('the build covers the workspaces that have source, the view last', () => {
  assert.equal(
    manifest().scripts.build,
    'npm run build --workspace packages/contract && npm run build --workspace packages/baori && npm run build --workspace packages/view',
  )
})

void test('test:tap runs the whole test suite with the TAP reporter paqad reads', () => {
  assert.equal(manifest().scripts['test:tap'], 'NODE_OPTIONS=--test-reporter=tap npm test')
  assert.match(read('.paqad/project-profile.yaml'), /^ {2}test: npm run test:tap$/m)
})

void test('RL-b084: typecheck references each workspace and its test and scripts folders that have a tsconfig.json', () => {
  const config = JSON.parse(read('tsconfig.json')) as References
  const referenced = config.references.map((reference) => reference.path)
  const withConfig = workspaces
    .flatMap((workspace) => [workspace, `${workspace}/test`, `${workspace}/scripts`])
    .filter((folder) => existsSync(join(root, folder, 'tsconfig.json')))
  assert.deepEqual(referenced, [...withConfig, 'test'])
  assert.ok(referenced.includes('packages/contract'))
  assert.deepEqual(manifest().workspaces, workspaces)
})

void test('runtime:build builds the guard command into bin/baori-guard', () => {
  const script = manifest().scripts['runtime:build']
  assert.equal(script, 'cd runtime && go build -o bin/baori-guard ./cmd/guard')
  assert.ok(existsSync(join(root, 'runtime/cmd/guard/main.go')), 'runtime/cmd/guard is missing')
})

void test('every workspace requires the same Node version as the root, 25 or later', () => {
  const required = manifest().engines?.node
  assert.equal(required, '>=25')
  for (const workspace of workspaces) {
    const own = manifest(join(workspace, 'package.json')).engines?.node
    assert.equal(own, required, `${workspace} engines.node is ${own ?? 'missing'}`)
  }
})

void test('AC-8: the contract tests fail when coverage of src falls below 95 percent', () => {
  const script = manifest('packages/contract/package.json').scripts.test
  assert.ok(script !== undefined, 'the contract test script is missing')
  assert.match(script, /--experimental-test-coverage/)
  for (const figure of ['lines', 'branches', 'functions']) {
    assert.match(script, new RegExp(`--test-coverage-${figure}=95\\b`))
  }
  assert.match(script, /--test-coverage-include='src\/\*\*'/)
  assert.match(script, /--test-coverage-exclude='src\/types\.ts'/)
})

void test('AC-9: ESLint and Prettier report nothing in packages/contract', () => {
  exits(bin('eslint'), ['packages/contract'])
  exits(bin('prettier'), ['--check', 'packages/contract/**/*.ts'])
})

void test('AC-10: the base tsconfig turns on the four strict flags and the build typechecks', () => {
  const base = JSON.parse(read('tsconfig.base.json')) as {
    compilerOptions: Record<string, unknown>
  }
  const flags = [
    'noUncheckedIndexedAccess',
    'exactOptionalPropertyTypes',
    'noImplicitOverride',
    'noFallthroughCasesInSwitch',
  ]
  for (const flag of flags) assert.equal(base.compilerOptions[flag], true, `${flag} is not on`)
  exits(bin('tsc'), ['-b'])
})

void test('AC-13: typecheck and runtime:build run green with the specified Node and test gate', () => {
  exits('npm', ['run', 'typecheck'])
  exits('npm', ['run', 'runtime:build'])
  assert.ok(
    existsSync(join(root, 'runtime/bin/baori-guard')),
    'runtime/bin/baori-guard was not built',
  )
  assert.equal(manifest().engines?.node, '>=25')
  assert.match(manifest().scripts.test ?? '', /^npm run test --workspaces --if-present/)
  const contract = manifest('packages/contract/package.json').scripts.test ?? ''
  assert.match(contract, /--experimental-test-coverage/)
  assert.match(contract, /test\/\*\.test\.ts$/)
})

const strictFlags = [
  'strict',
  'noUncheckedIndexedAccess',
  'exactOptionalPropertyTypes',
  'noFallthroughCasesInSwitch',
  'isolatedModules',
  'verbatimModuleSyntax',
]

interface Config {
  extends?: string
  compilerOptions: Record<string, unknown>
}

const config = (path: string): Config => JSON.parse(read(path)) as Config
const starter = (): Config => config('packages/baori/tsconfig.starter.json')

void test('AC-15: the starter sets every strict flag of the base except noImplicitOverride', () => {
  const base = config('tsconfig.base.json').compilerOptions
  const strictInBase = Object.keys(base).filter((name) => strictFlags.includes(name))
  assert.deepEqual(strictInBase.sort(), [...strictFlags].sort())
  for (const flag of strictFlags) assert.equal(starter().compilerOptions[flag], true, flag)
})

void test('AC-15: the starter leaves noImplicitOverride and composite unset', () => {
  assert.ok(!('noImplicitOverride' in starter().compilerOptions))
  assert.ok(!('composite' in starter().compilerOptions))
})

void test('a temporary project a CLI test makes is outside lint, format and the typed lint', async () => {
  const file = join(root, 'test/__fixtures__/tmp-abc123/app/agents/solo/Solo.ts')
  assert.equal(await new ESLint({ cwd: root }).isPathIgnored(file), true)
  const ignorePath = join(root, '.prettierignore')
  assert.equal((await getFileInfo(file, { ignorePath })).ignored, true)
  const { exclude } = JSON.parse(read('test/tsconfig.json')) as { exclude: string[] }
  assert.ok(exclude.includes('__fixtures__/tmp-*'))
})

void test("a package test's fixture copy is outside git, lint, format and duplicates, so a gate test running beside it never reads it", async () => {
  const file = join(root, 'packages/baori/test/__fixtures__/tmp-abc123/app/agents/shop/Shop.ts')
  assert.equal(await new ESLint({ cwd: root }).isPathIgnored(file), true)
  const ignorePath = join(root, '.prettierignore')
  assert.equal((await getFileInfo(file, { ignorePath })).ignored, true)
  const ignored = spawnSync('git', ['check-ignore', '-q', file], { cwd: root })
  assert.equal(ignored.status, 0)
  assert.equal((JSON.parse(read('.jscpd.json')) as { gitignore: boolean }).gitignore, true)
})

void test('AC-15: the demo extends the starter and turns none of its flags off', () => {
  const demo = config('examples/acme-shop/tsconfig.json')
  assert.equal(demo.extends, 'baori/tsconfig.starter.json')
  for (const flag of strictFlags) assert.notEqual(demo.compilerOptions[flag], false, flag)
})

void test('AC-41: the root build and typecheck cover the view, and its output is never committed', () => {
  assert.match(manifest().scripts.build ?? '', /--workspace packages\/view/)
  const references = (JSON.parse(read('tsconfig.json')) as References).references
  assert.ok(references.some((reference) => reference.path === 'packages/view'))
  assert.ok(read('.gitignore').split('\n').includes('packages/view/static/'))
})

void test('AC-1: every workspace with source has build and test scripts the root runs', () => {
  for (const workspace of ['packages/contract', 'packages/baori', 'packages/view']) {
    const { scripts } = manifest(`${workspace}/package.json`)
    assert.ok(scripts.build !== undefined && scripts.test !== undefined, workspace)
  }
  assert.match(manifest().scripts.test ?? '', /^npm run test --workspaces .*test:go/)
})

void test('AC-1: npm test runs the tests of both connector packages, which need no key and no network', () => {
  assert.match(manifest().scripts.test ?? '', /npm run test --workspaces --if-present/)
  for (const workspace of ['packages/connector-slack', 'packages/connector-stripe']) {
    assert.ok((manifest().workspaces ?? []).includes(workspace), workspace)
    const scripts = manifest(`${workspace}/package.json`).scripts
    assert.match(scripts.test ?? '', /^node --test /, workspace)
    assert.deepEqual(Object.keys(scripts), ['test'], `${workspace} runs nothing on install`)
  }
})

const connectorSources = [
  'packages/connector-slack',
  'packages/connector-stripe',
  'test/connectors',
  'test/__fixtures__/connector-desk/app',
]
const sourceFiles = (folder: string): string[] =>
  readdirSync(join(root, folder), { recursive: true, encoding: 'utf8' })
    .filter((name) => /\.(?:ts|js)$/.test(name) && !name.includes('node_modules'))
    .map((name) => join(folder, name))

void test('AC-55: the connector packages, the fixture agent and the test support hold no comment line, no em dash and no long file', () => {
  const files = connectorSources.flatMap(sourceFiles)
  assert.ok(files.length >= 14)
  for (const file of files) {
    const lines = read(file).split('\n')
    assert.ok(lines.length <= 150, `${file} is over 150 lines`)
    assert.ok(
      !lines.some((line) => /^\s*\/\/(?! eslint-)/.test(line)),
      `${file} has a comment line`,
    )
    assert.ok(!read(file).includes('\u2014'), `${file} has an em dash`)
  }
})
