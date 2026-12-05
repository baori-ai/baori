import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const ENV = '.paqad/scripts/rules/baori/security-by-default/003-env-outside-config'
const FAKES = '.paqad/scripts/rules/baori/code-shape/006-no-direct-fake-import'

interface Finding {
  readonly file: string
  readonly message: string
}

const filesIn = (folder: string): string[] =>
  readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(folder, join(entry.parentPath, entry.name)))
    .sort()

function findings(script: string, side: 'pass' | 'fail'): Finding[] {
  const projectRoot = join(root, script, '__fixtures__', side)
  const input = JSON.stringify({ projectRoot, files: filesIn(projectRoot) })
  const out = execFileSync(process.execPath, [join(root, `${script}.mjs`)], { input })
  return (JSON.parse(out.toString()) as { findings: Finding[] }).findings
}

void test('AC-18: process.env or env() in a tool is a finding, and env() inside config/ is not', () => {
  assert.deepEqual(findings(ENV, 'pass'), [])
  const failed = findings(ENV, 'fail')
  assert.deepEqual(
    [...new Set(failed.map(({ file }) => file))],
    ['app/support/tools/ReadKey.ts', 'app/support/tools/TrackParcel.ts', 'entries/agents.ts'],
  )
  assert.match(
    failed[0]?.message ?? '',
    /reads env\(\)\. Read env keys only in config\/connections\.ts/,
  )
})

void test("AC-19: this.connection('shop') passes, and any import or re-export of app/fakes/ is a finding", () => {
  assert.deepEqual(findings(FAKES, 'pass'), [])
  const failed = findings(FAKES, 'fail')
  assert.deepEqual(
    failed.map(({ file }) => file),
    [
      'app/support/tools/LookupOrder.ts',
      'app/tools/Lazy.ts',
      'app/tools/MultiLine.ts',
      'app/tools/Reexport.ts',
      'app/tools/SideEffect.ts',
      'app/tools/StarExport.ts',
    ],
  )
  assert.match(failed[0]?.message ?? '', /imports \.\.\/\.\.\/fakes\/shop\.js from app\/fakes\//)
})

const BASE = '1f4e6913572e327aa04c35b4870941e17e74a348'
const lines = (text: string): string[] => text.split('\n').filter((line) => line !== '')
const git = (...args: string[]): string[] =>
  lines(execFileSync('git', args, { cwd: root, encoding: 'utf8' })).filter((file) =>
    existsSync(join(root, file)),
  )

function treeFindings(script: string, files: readonly string[]): Finding[] {
  const input = JSON.stringify({ projectRoot: root, files })
  const out = execFileSync(process.execPath, [join(root, `${script}.mjs`)], { input })
  return (JSON.parse(out.toString()) as { findings: Finding[] }).findings
}

void test('AC-29: both new scripts are registered and find nothing in the tracked tree', () => {
  const map = readFileSync(join(root, 'docs/instructions/rules/rule-script-map.yml'), 'utf8')
  const tracked = git('ls-files')
  for (const script of [ENV, FAKES]) {
    assert.ok(map.includes(`path: ${script}.mjs`), script)
    assert.deepEqual(treeFindings(script, tracked), [])
  }
})

void test('AC-30: no file this change touches has an em dash, a code comment or an oversized folder', () => {
  const changed = git('diff', '--name-only', BASE)
  assert.ok(changed.includes('packages/baori/src/connections/health.ts'))
  const checks = [
    'constitution/001-no-em-dash',
    'code-shape/001-no-code-comments-ts',
    'code-shape/002-no-code-comments-go',
    'code-shape/003-directory-size',
  ]
  for (const check of checks) {
    assert.deepEqual(treeFindings(`.paqad/scripts/rules/baori/${check}`, changed), [], check)
  }
})
