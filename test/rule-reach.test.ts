import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const EM_DASH = '.paqad/scripts/rules/baori/constitution/001-no-em-dash.mjs'
const COMMENTS = '.paqad/scripts/rules/baori/code-shape/001-no-code-comments-ts.mjs'
const DASH = String.fromCodePoint(0x2014)

const flagged = (script: string, file: string, text: string): boolean => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-reach-'))
  try {
    mkdirSync(dirname(join(dir, file)), { recursive: true })
    writeFileSync(join(dir, file), text)
    const input = JSON.stringify({ projectRoot: dir, files: [file] })
    const output = execFileSync('node', [join(root, script)], { input, encoding: 'utf8' })
    return (JSON.parse(output) as { findings: unknown[] }).findings.length > 0
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

void test('AC-4: the em dash rule reads the React scripts as well as the Baori ones', () => {
  assert.ok(flagged(EM_DASH, '.paqad/scripts/rules/react/x/001.mjs', `a ${DASH} b\n`))
  assert.ok(flagged(EM_DASH, '.paqad/scripts/rules/baori/x/001.mjs', `a ${DASH} b\n`))
  assert.ok(!flagged(EM_DASH, '.paqad/scripts/rules/react/x/001/__fixtures__/a.md', `a ${DASH}\n`))
  assert.ok(!flagged(EM_DASH, '.paqad/skills/x.md', `a ${DASH} b\n`))
})

void test('AC-4: the comment rule reads .mjs, .cjs and .js as well as TypeScript', () => {
  const inBody = 'export const f = () => {\n  // why this runs\n  return 1\n}\n'
  for (const file of ['scripts/a.mjs', 'scripts/a.cjs', 'scripts/a.js', 'scripts/a.ts']) {
    assert.ok(flagged(COMMENTS, file, inBody), file)
  }
  const above = '/** What this holds. */\nexport const f = () => 1\n'
  assert.ok(!flagged(COMMENTS, 'scripts/a.mjs', above))
})
