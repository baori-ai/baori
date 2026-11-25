import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

/** The folders the contracts and signing change adds or rewrites, checked by the rule scripts. */
const SIGNING_FOLDERS = [
  'packages/contract/src/signing',
  'packages/contract/src/pinning',
  'packages/contract/schema',
  'packages/contract/scripts',
  'runtime/internal/dsse',
  'runtime/internal/dsse/keyless',
  'runtime/internal/contract',
  'runtime/internal/egret',
  'runtime/internal/egret/apply',
  'runtime/internal/egret/conformance',
  'runtime/internal/callers/egret',
  'runtime/internal/callers/stepup',
  'runtime/internal/peers',
  'runtime/internal/learning/licence',
  'runtime/cmd/standinegret',
  'scripts/npm-release',
]

/** The files the change adds outside those folders. */
const SIGNING_FILES = [
  'scripts/npm-release.mjs',
  'test/workflow-guard.test.ts',
  'test/npm-publish-metadata.test.ts',
  'test/cross-language-signing.test.ts',
  'test/contract-consumer.test.ts',
  'test/module-map.test.ts',
]

/** The Go packages the change adds, each held to the coverage floor. */
const SIGNING_GO_PACKAGES = [
  'runtime/internal/dsse',
  'runtime/internal/dsse/keyless',
  'runtime/internal/contract',
]

const RULE_SCRIPTS = [
  '.paqad/scripts/rules/baori/constitution/001-no-em-dash.mjs',
  '.paqad/scripts/rules/baori/writing/001-no-issue-numbers.mjs',
  '.paqad/scripts/rules/baori/code-shape/003-directory-size.mjs',
]

/** Whether a file name is Go source that is not a test. */
const isGoSource = (name: string): boolean => name.endsWith('.go') && !name.endsWith('_test.go')

/** Whether the coverage floor script leaves a package's folder out. */
const leftOutByFloor = (floor: string, dir: string): boolean => {
  const listed = /LEFT_OUT_DIRS = new Set\(\[([^\]]*)\]/.exec(floor)?.[1] ?? ''
  return dir.split('/').some((part) => listed.includes(`'${part}'`))
}

const filesIn = (root: string, folder: string): string[] =>
  readdirSync(join(root, folder), { withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => `${folder}/${entry.name}`)

/** Runs the em dash, issue number and folder size rule scripts over the change's files and gives every finding. */
const signingRuleFindings = (root: string): string[] => {
  const files = [...SIGNING_FOLDERS.flatMap((folder) => filesIn(root, folder)), ...SIGNING_FILES]
  return RULE_SCRIPTS.flatMap((script) => {
    const ran = spawnSync(process.execPath, [script], {
      cwd: root,
      input: JSON.stringify({ projectRoot: root, files }),
      encoding: 'utf8',
    })
    if (ran.status !== 0) return [`${script} failed: ${ran.stderr}`]
    const { findings } = JSON.parse(ran.stdout) as {
      findings: { file: string; message: string }[]
    }
    return findings.map((one) => `${one.file}: ${one.message}`)
  })
}

/**
 * Asserts the change's files have no em dash, issue number or folder over 12 source files, and that every Go package
 * it adds has source and tests and sits under the 95 percent coverage floor npm run test:go enforces.
 */
export const assertSigningCovered = (root: string): void => {
  assert.deepEqual(signingRuleFindings(root), [], 'the rule scripts have findings')
  const read = (path: string): string => readFileSync(join(root, path), 'utf8')
  const floor = read('scripts/go-coverage-floor.mjs')
  assert.match(floor, /GO_COVERAGE_FLOOR = 95/)
  assert.match(read('package.json'), /go test .*\.\/\.\.\. .*go-coverage-floor\.mjs/)
  for (const dir of SIGNING_GO_PACKAGES) {
    const names = readdirSync(join(root, dir))
    assert.ok(names.some(isGoSource), `${dir} has no Go source`)
    assert.ok(
      names.some((name) => name.endsWith('_test.go')),
      `${dir} has no Go tests`,
    )
    assert.ok(!leftOutByFloor(floor, dir), `the floor leaves out ${dir}`)
  }
}
