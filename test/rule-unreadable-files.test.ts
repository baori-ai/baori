import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const scripts = join(root, '.paqad/scripts/rules/baori')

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
