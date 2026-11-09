import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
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

void test("AC-19: this.connection('shop') passes, and a tool importing app/fakes/shop.ts is a finding", () => {
  assert.deepEqual(findings(FAKES, 'pass'), [])
  const failed = findings(FAKES, 'fail')
  assert.deepEqual(
    failed.map(({ file }) => file),
    ['app/support/tools/LookupOrder.ts', 'app/tools/Lazy.ts'],
  )
  assert.match(failed[0]?.message ?? '', /imports \.\.\/\.\.\/fakes\/shop\.js from app\/fakes\//)
})
