import assert from 'node:assert/strict'
import { execFileSync, spawnSync, type SpawnSyncReturns } from 'node:child_process'
import {
  chmodSync,
  copyFileSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const rulesRoot = join(root, '.paqad/scripts/rules')
const scripts = join(rulesRoot, 'baori')

const CASES = [
  ['contract/001-schema-dialect-id', 'packages/contract/schema/broken.json'],
  ['contract/002-closed-objects', 'packages/contract/schema/broken.json'],
  ['contract/004-custom-event-names', 'packages/contract/schema/broken.json'],
  ['framework-surface/001-package-surface', 'packages/broken/package.json'],
  ['framework-surface/002-no-install-scripts', 'packages/broken/package.json'],
  ['constitution/002-no-model-sdk', 'packages/broken/package.json'],
  ['testing/001-coverage-floor', 'packages/broken/package.json'],
  ['testing/002-no-third-party-test-libs', 'packages/broken/package.json'],
  ['go/005-race-in-go-test', 'broken/package.json'],
  ['typescript/001-strict-tsconfig', 'packages/broken/tsconfig.json'],
  ['typescript/006-root-lint-config', '.prettierrc.json'],
] as const

interface Report {
  readonly findings: readonly {
    readonly file: string
    readonly line?: number
    readonly message: string
  }[]
}

const judged = (script: string, file: string): Report => {
  const projectRoot = join(scripts, script, '__fixtures__/fail')
  const input = JSON.stringify({ projectRoot, files: [file] })
  const output = execFileSync('node', [join(scripts, `${script}.mjs`)], {
    input,
    encoding: 'utf8',
    cwd: dirname(projectRoot),
  })
  return JSON.parse(output) as Report
}

for (const [script, file] of CASES) {
  void test(`INV-3: AC-6: ${script} reports a file it cannot parse, by name`, () => {
    const { findings } = judged(script, file)
    assert.deepEqual(
      findings.map((finding) => finding.file),
      [file],
    )
    for (const { message } of findings) assert.match(message, /is not valid JSON/)
  })
}

const inTemp = (use: (dir: string) => void): void => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-rule-read-'))
  try {
    use(dir)
  } finally {
    for (const entry of readdirSync(dir, { recursive: true, withFileTypes: true })) {
      chmodSync(join(entry.parentPath, entry.name), entry.isDirectory() ? 0o755 : 0o644)
    }
    rmSync(dir, { recursive: true, force: true })
  }
}

const put = (dir: string, file: string, text: string): void => {
  mkdirSync(dirname(join(dir, file)), { recursive: true })
  writeFileSync(join(dir, file), text)
}

const run = (script: string, projectRoot: string, files: string[]): SpawnSyncReturns<string> =>
  spawnSync('node', [script], {
    input: JSON.stringify({ projectRoot, files }),
    encoding: 'utf8',
  })

const baori = (script: string): string => join(scripts, `${script}.mjs`)
const coding = (script: string): string =>
  join(root, '.paqad/scripts/rules/coding/stacks', `${script}.mjs`)
const NODE_LIBRARY = 'node-library/conventions'

const READS: readonly (readonly [string, string])[] = [
  [baori('code-shape/001-no-code-comments-ts'), 'packages/x/src/a.ts'],
  [baori('code-shape/002-no-code-comments-go'), 'runtime/a.go'],
  [baori('code-shape/003-directory-size'), 'packages/x/src/a.ts'],
  [baori('code-shape/004-code-under-app'), 'src/a.ts'],
  [baori('code-shape/005-cross-module-import'), 'app/m/agents/a/a.ts'],
  [baori('constitution/001-no-em-dash'), 'README.md'],
  [baori('constitution/002-no-model-sdk'), 'packages/x/src/a.ts'],
  [baori('constitution/003-contract-generated-types'), 'packages/contract/src/types.ts'],
  [baori('constitution/004-go-no-require'), 'runtime/go.mod'],
  [baori('contract/001-schema-dialect-id'), 'packages/contract/schema/x.json'],
  [baori('contract/002-closed-objects'), 'packages/contract/schema/x.json'],
  [baori('contract/004-custom-event-names'), 'packages/contract/schema/x.json'],
  [baori('framework-surface/001-package-surface'), 'packages/x/package.json'],
  [baori('framework-surface/002-no-install-scripts'), 'packages/x/package.json'],
  [baori('go/001-no-tool-directive'), 'runtime/go.mod'],
  [baori('go/002-channel-size'), 'runtime/a.go'],
  [baori('go/003-package-naming'), 'runtime/a.go'],
  [baori('go/004-no-sleep-in-tests'), 'runtime/a_test.go'],
  [baori('go/005-race-in-go-test'), 'packages/x/package.json'],
  [baori('naming-grammar/001-no-class-suffix'), 'packages/x/src/a.ts'],
  [baori('naming-grammar/002-time-verbs-not-strings'), 'packages/x/src/a.ts'],
  [baori('security-by-default/001-no-provider-keys'), 'README.md'],
  [baori('testing/001-coverage-floor'), 'packages/x/package.json'],
  [baori('testing/002-no-third-party-test-libs'), 'packages/x/package.json'],
  [baori('testing/004-test-name'), 'packages/x/test/a.test.ts'],
  [baori('testing/005-no-focus-or-skip'), 'packages/x/test/a.test.ts'],
  [baori('testing/006-no-real-timers'), 'packages/x/test/a.test.ts'],
  [baori('typescript/001-strict-tsconfig'), 'tsconfig.json'],
  [baori('typescript/002-named-exports'), 'packages/x/src/a.ts'],
  [baori('typescript/003-node-prefix'), 'packages/x/src/a.ts'],
  [baori('typescript/004-import-groups'), 'packages/x/src/a.ts'],
  [baori('typescript/005-env-in-config'), 'packages/x/src/a.ts'],
  [baori('typescript/006-root-lint-config'), '.prettierrc.json'],
  [baori('typescript/007-eslint-disable-form'), 'packages/x/src/a.ts'],
  [baori('writing/001-no-issue-numbers'), 'README.md'],
  [baori('writing/003-no-filler-words'), 'README.md'],
  [coding(`${NODE_LIBRARY}/001-optional-peer-meta`), 'packages/x/package.json'],
  [coding(`${NODE_LIBRARY}/002-side-effects-false`), 'packages/x/package.json'],
]

const shortName = (script: string): string => relative(rulesRoot, script)

/** Scripts only look at a package's manifest when its src folder is there. */
const withPackageSrc = (dir: string): void => {
  mkdirSync(join(dir, 'packages/x/src'), { recursive: true })
}

for (const [script, file] of READS) {
  void test(`INV-3: AC-6: ${shortName(script)} stops and names a file it cannot read`, () => {
    inTemp((dir) => {
      withPackageSrc(dir)
      put(dir, file, '{}\n')
      chmodSync(join(dir, file), 0o000)
      const { status, stderr } = run(script, dir, [file])
      assert.notEqual(status, 0, stderr)
      assert.match(stderr, /cannot read/)
      assert.ok(stderr.includes(file), stderr)
    })
  })

  void test(`AC-6: ${shortName(script)} treats a deleted path as nothing to judge`, () => {
    inTemp((dir) => {
      const { status, stderr } = run(script, dir, [file])
      assert.equal(status, 0, stderr)
    })
  })
}

void test('INV-3: AC-6: testing/003 stops when it cannot list the folder beside a Go test', () => {
  inTemp((dir) => {
    put(dir, 'runtime/test/a_test.go', 'package a\n')
    chmodSync(join(dir, 'runtime/test'), 0o000)
    const { status, stderr } = run(baori('testing/003-test-location'), dir, [
      'runtime/test/a_test.go',
    ])
    chmodSync(join(dir, 'runtime/test'), 0o755)
    assert.notEqual(status, 0, stderr)
    assert.match(stderr, /cannot read runtime\/test/)
  })
})

const LOADS_TYPESCRIPT = [
  'typescript/002-named-exports',
  'typescript/003-node-prefix',
  'typescript/004-import-groups',
  'typescript/005-env-in-config',
  'typescript/007-eslint-disable-form',
  'code-shape/001-no-code-comments-ts',
]

for (const script of LOADS_TYPESCRIPT) {
  void test(`INV-3: AC-6: ${script} exits non-zero when typescript cannot load`, () => {
    inTemp((dir) => {
      const copy = join(dir, 'lonely.mjs')
      copyFileSync(baori(script), copy)
      put(dir, 'packages/x/src/a.ts', "export const a = 1\nimport fs from 'fs'\n")
      const { status, stderr, stdout } = run(copy, dir, ['packages/x/src/a.ts'])
      assert.notEqual(status, 0, stdout)
      assert.match(stderr, /typescript cannot be loaded/)
    })
  })

  void test(`INV-3: AC-6: ${script} reports a TypeScript file that does not parse`, () => {
    inTemp((dir) => {
      const file = 'packages/x/src/a.ts'
      put(dir, file, 'export const = (\n')
      const { status, stdout, stderr } = run(baori(script), dir, [file])
      assert.equal(status, 0, stderr)
      const { findings } = JSON.parse(stdout) as Report
      assert.ok(
        findings.some(
          (finding) => finding.file === file && finding.message.includes('does not parse'),
        ),
        stdout,
      )
    })
  })
}

const judgedIn = (dir: string, script: string, files: string[]): Report['findings'] => {
  const { status, stdout, stderr } = run(script, dir, files)
  assert.equal(status, 0, stderr)
  const report = JSON.parse(stdout) as Report
  return report.findings
}

const CONTRACT_003 = baori('contract/003-enums-in-examples')
const SCHEMA = 'packages/contract/schema/plan.json'
const ENUM_SCHEMA = '{"$defs":{"status":{"enum":["open"]}}}\n'

void test('INV-3: AC-6: contract/003 reports a walked example .json that does not parse', () => {
  inTemp((dir) => {
    put(dir, SCHEMA, ENUM_SCHEMA)
    put(dir, 'packages/contract/examples/good.json', '{"status":"open"}\n')
    put(dir, 'packages/contract/examples/bad.json', '{ not json\n')
    const findings = judgedIn(dir, CONTRACT_003, [SCHEMA])
    assert.deepEqual(
      findings.map((finding) => finding.file),
      ['packages/contract/examples/bad.json'],
    )
    assert.match(findings[0]?.message ?? '', /is not valid JSON/)
  })
})

void test('INV-3: AC-6: contract/003 reports a walked .jsonl line that does not parse', () => {
  inTemp((dir) => {
    put(dir, SCHEMA, ENUM_SCHEMA)
    const events = 'packages/contract/examples/events.jsonl'
    put(dir, events, '{"status":"open"}\n{ not json\n')
    const findings = judgedIn(dir, CONTRACT_003, [SCHEMA])
    assert.deepEqual(
      findings.map(({ file, line }) => [file, line]),
      [[events, 2]],
    )
  })
})

void test('INV-3: AC-6: contract/003 reports a schema that does not parse', () => {
  inTemp((dir) => {
    put(dir, SCHEMA, ENUM_SCHEMA)
    put(dir, 'packages/contract/examples/good.json', '{"status":"open"}\n')
    const broken = 'packages/contract/schema/broken.json'
    put(dir, broken, '{ not json\n')
    const findings = judgedIn(dir, CONTRACT_003, [SCHEMA])
    assert.deepEqual(
      findings.map((finding) => finding.file),
      [broken],
    )
  })
})

void test('INV-3: AC-6: contract/003 stops when it cannot read a walked example', () => {
  inTemp((dir) => {
    put(dir, SCHEMA, ENUM_SCHEMA)
    const example = 'packages/contract/examples/locked.json'
    put(dir, example, '{"status":"open"}\n')
    chmodSync(join(dir, example), 0o000)
    const { status, stderr } = run(CONTRACT_003, dir, [SCHEMA])
    assert.notEqual(status, 0, stderr)
    assert.ok(stderr.includes(example), stderr)
  })
})

void test('INV-3: AC-6: constitution/003 reports a walked schema that does not parse', () => {
  inTemp((dir) => {
    const types = 'packages/contract/src/types.ts'
    put(
      dir,
      types,
      '/* Generated from schema/*.json by scripts/generate-types.ts. Do not edit. */\n',
    )
    const broken = 'packages/contract/schema/broken.json'
    put(dir, broken, '{ not json\n')
    const findings = judgedIn(dir, baori('constitution/003-contract-generated-types'), [types])
    assert.deepEqual(
      findings.map((finding) => finding.file),
      [broken],
    )
    assert.match(findings[0]?.message ?? '', /is not valid JSON/)
  })
})

void test('INV-3: AC-6: framework-surface/001 reports a root package.json that does not parse', () => {
  inTemp((dir) => {
    put(dir, 'package.json', '{ not json\n')
    const findings = judgedIn(dir, baori('framework-surface/001-package-surface'), ['README.md'])
    assert.deepEqual(
      findings.map((finding) => finding.file),
      ['package.json'],
    )
  })
})

for (const script of [
  `${NODE_LIBRARY}/001-optional-peer-meta`,
  `${NODE_LIBRARY}/002-side-effects-false`,
]) {
  void test(`INV-3: AC-6: coding/${script} reports a package.json that does not parse`, () => {
    inTemp((dir) => {
      const file = 'packages/x/package.json'
      put(dir, file, '{ not json\n')
      const findings = judgedIn(dir, coding(script), [file])
      assert.deepEqual(
        findings.map((finding) => finding.file),
        [file],
      )
      assert.match(findings[0]?.message ?? '', /is not valid JSON/)
    })
  })
}
