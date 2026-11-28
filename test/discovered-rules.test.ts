import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'

// The tooling checks of the rules from rules discovery rd-20261116-025342.

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

void test('AC-33: the baori package declares @standard-schema/spec ^1.1.0 and resolves 1.1.0 or later', () => {
  const manifest = JSON.parse(read('packages/baori/package.json')) as {
    dependencies: Record<string, string>
  }
  assert.equal(manifest.dependencies['@standard-schema/spec'], '^1.1.0')
  const installed = JSON.parse(read('node_modules/@standard-schema/spec/package.json')) as {
    version: string
  }
  const [major = 0, minor = 0] = installed.version.split('.').map(Number)
  assert.ok(major > 1 || (major === 1 && minor >= 1), `installed ${installed.version}`)
})

void test('AC-14: the baori API page teaches .meta() for descriptions and no .describe()', () => {
  const page = read('packages/baori/api.md')
  assert.equal(page.includes('.describe('), false)
  assert.ok(page.includes(".meta({ description: 'it looks clean' })"))
})

interface Validating {
  readonly '~standard': {
    readonly validate: (value: unknown) => Promise<{ readonly issues?: readonly unknown[] }>
  }
}

void test('AC-11: example inputs refuse an unknown key, and every open input states why', async () => {
  const example = pathToFileURL(
    join(root, 'examples/acme-shop/agents/app/support/tools/LookupOrder.ts'),
  )
  const { LookupOrder } = (await import(example.href)) as {
    LookupOrder: new () => { readonly input: Validating }
  }
  const { input } = new LookupOrder()
  const refused = await input['~standard'].validate({ orderId: 'o-1', extra: true })
  assert.ok(refused.issues !== undefined && refused.issues.length > 0)
  const grep = (pattern: string): string[] =>
    spawnSync('git', ['grep', '-l', '-E', pattern, '--', '*.ts', ':!docs', ':!.paqad'], {
      cwd: root,
      encoding: 'utf8',
    })
      .stdout.split('\n')
      .filter(Boolean)
  assert.deepEqual(grep('input = z\\.object\\('), [])
  const open = [
    'examples/lead-follow-up/agents/app/sales/schemas/Lead.ts',
    ...grep('input = z\\.looseObject\\('),
  ]
  open.push('packages/baori/test/__fixtures__/worker-shop/app/tools/attacks.ts')
  for (const file of open) {
    assert.match(read(file), /Open on purpose \(looseObject\)/, `${file} is open with no reason`)
  }
})

void test('AC-21: lefthook.yml asks for lefthook 2.2.2 or later', () => {
  assert.match(read('lefthook.yml'), /^min_version: 2\.2\.2$/mu)
})

void test('AC-21: the root .gitignore ignores *.local and no *.local file is tracked', () => {
  const ignores = read('.gitignore').split('\n')
  assert.ok(ignores.includes('*.local'))
  const checked = spawnSync('git', ['check-ignore', '-q', 'packages/baori/.env.local'], {
    cwd: root,
  })
  assert.equal(checked.status, 0)
  const tracked = spawnSync('git', ['ls-files', '*.local', '**/*.local'], {
    cwd: root,
    encoding: 'utf8',
  })
  assert.equal(tracked.stdout, '')
})

interface Compiler {
  readonly compilerOptions: Record<string, unknown>
}

void test('AC-16: the base and starter tsconfig erase-only, check side-effect imports, ES2023, and tsc -b is clean', () => {
  for (const path of ['tsconfig.base.json', 'packages/baori/tsconfig.starter.json']) {
    const { compilerOptions: options } = JSON.parse(read(path)) as Compiler
    assert.equal(options.erasableSyntaxOnly, true, path)
    assert.equal(options.noUncheckedSideEffectImports, true, path)
    assert.equal(options.libReplacement, false, path)
    assert.equal(options.target, 'ES2023', path)
    assert.ok((options.lib as string[]).includes('ES2023'), path)
  }
  const { compilerOptions: view } = JSON.parse(read('packages/view/tsconfig.json')) as Compiler
  assert.ok((view.lib as string[]).includes('ES2023'))
  const built = spawnSync(join(root, 'node_modules/.bin/tsc'), ['-b'], {
    cwd: root,
    encoding: 'utf8',
  })
  assert.equal(built.status, 0, built.stdout)
})

void test('AC-18: contract and baori emit their declarations under isolatedDeclarations with no error', () => {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-declarations-'))
  try {
    for (const name of ['contract', 'baori']) {
      const config = `packages/${name}/tsconfig.json`
      const { compilerOptions: options } = JSON.parse(read(config)) as Compiler
      assert.equal(options.isolatedDeclarations, true, config)
      const emitted = spawnSync(
        join(root, 'node_modules/.bin/tsc'),
        [
          '-p',
          config,
          '--emitDeclarationOnly',
          '--composite',
          'false',
          '--incremental',
          'false',
          '--outDir',
          join(scratch, name),
        ],
        { cwd: root, encoding: 'utf8' },
      )
      assert.equal(emitted.status, 0, emitted.stdout)
    }
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
})

void test('AC-17: knip treats config hints as errors, uses no ignore key, and passes', () => {
  const config = JSON.parse(read('knip.json')) as {
    readonly treatConfigHintsAsErrors?: boolean
    readonly workspaces: Record<string, Record<string, unknown>>
  } & Record<string, unknown>
  assert.equal(config.treatConfigHintsAsErrors, true)
  assert.equal('ignore' in config, false)
  for (const [name, workspace] of Object.entries(config.workspaces)) {
    assert.equal('ignore' in workspace, false, name)
  }
  const run = spawnSync(join(root, 'node_modules/.bin/knip'), [], { cwd: root, encoding: 'utf8' })
  assert.equal(run.status, 0, run.stdout)
})

void test('AC-20: jscpd reads JavaScript and npm run duplicates finds no clone', () => {
  const config = JSON.parse(read('.jscpd.json')) as { readonly format: readonly string[] }
  assert.ok(config.format.includes('javascript'))
  const run = spawnSync(join(root, 'node_modules/.bin/jscpd'), [], { cwd: root, encoding: 'utf8' })
  assert.equal(run.status, 0, run.stdout)
  assert.match(run.stdout, /Found 0 clones/u)
})

void test('AC-19: Prettier is pinned, checks the whole tree, and leaves out only managed or generated files', () => {
  const manifest = JSON.parse(read('package.json')) as {
    readonly scripts: Record<string, string>
    readonly devDependencies: Record<string, string>
  }
  assert.match(manifest.devDependencies.prettier ?? '', /^\d+\.\d+\.\d+$/u)
  assert.equal(manifest.scripts['format:check'], 'prettier . --check')
  const ignored = read('.prettierignore')
    .split('\n')
    .filter((line) => line !== '' && !line.startsWith('#'))
  for (const wide of ['docs/', 'docs', '*.md', '**/*.md', 'packages/', 'runtime/']) {
    assert.equal(ignored.includes(wide), false, wide)
  }
  const run = spawnSync(join(root, 'node_modules/.bin/prettier'), ['.', '--check'], {
    cwd: root,
    encoding: 'utf8',
  })
  assert.equal(run.status, 0, run.stdout + run.stderr)
})

void test('AC-32: the six sharpened rules keep their scripts in the generated map, and npm run rules passes', () => {
  const map = read('docs/instructions/rules/rule-script-map.yml')
  assert.match(
    map,
    /^schema_version: 1\ngenerated_at: \S+\nrule_files_hash: sha256-[0-9a-f]{64}\n/u,
  )
  for (const id of ['RL-b6a9', 'RL-fed6', 'RL-79c6', 'RL-71a0', 'RL-f26f', 'RL-8d62']) {
    const entry = map.slice(map.indexOf(`  - id: ${id}\n`)).split('\n  - id: ')[0] ?? ''
    const [, script = ''] = /\n {6}- path: (\S+)\n/u.exec(entry) ?? []
    assert.ok(script.startsWith('.paqad/scripts/rules/'), id)
    assert.ok(existsSync(join(root, script)), `${id}: ${script}`)
  }
  const rules = spawnSync(process.execPath, ['scripts/rules.mjs'], { cwd: root, encoding: 'utf8' })
  assert.equal(rules.status, 0, rules.stdout + rules.stderr)
})
