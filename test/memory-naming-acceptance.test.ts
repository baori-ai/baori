import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const folder = '.paqad/scripts/rules/baori/naming-grammar'
const script = join(repo, folder, '003-noun-for-kept.mjs')
const fixtures = `${folder}/003-noun-for-kept/__fixtures__`
const under = '.paqad/scripts/rules/baori/code-shape/004-code-under-app'

interface Finding {
  readonly file: string
  readonly message: string
}

function judged(files: readonly string[]): Finding[] {
  const run = spawnSync(process.execPath, [script], {
    input: JSON.stringify({ projectRoot: repo, files }),
    encoding: 'utf8',
  })
  assert.equal(run.status, 0, run.stderr)
  return (JSON.parse(run.stdout) as { findings: Finding[] }).findings
}

void test('AC-81: a class named CustomerMemory or PolicyKnowledge is refused by the noun rule', () => {
  const found = judged([
    `${fixtures}/fail/1-CustomerMemory.ts`,
    `${fixtures}/fail/2-PolicyKnowledge.ts`,
  ])
  assert.deepEqual(
    found.map((one) => one.message.split(': ')[1]),
    ['CustomerMemory ends in Memory.', 'PolicyKnowledge ends in Knowledge.'],
  )
})

void test('AC-81: CustomerNotes and Policies pass the noun rule', () => {
  assert.deepEqual(
    judged([`${fixtures}/pass/1-CustomerNotes.ts`, `${fixtures}/pass/2-Policies.ts`]),
    [],
  )
})

void test('AC-81: the deployment settings call the server memory RAM', () => {
  const settings = readFileSync(join(repo, 'docs/requirements.md'), 'utf8')
    .split('\n')
    .find((line) => line.startsWith('- Deployment settings live on the platform'))
  assert.match(
    settings ?? '',
    /the server's memory is called RAM, so the word Memory keeps one meaning/,
  )
})

function underApp(side: 'fail' | 'pass', files: readonly string[]): string[] {
  const run = spawnSync(process.execPath, [join(repo, `${under}.mjs`)], {
    input: JSON.stringify({ projectRoot: join(repo, `${under}/__fixtures__/${side}`), files }),
    encoding: 'utf8',
  })
  assert.equal(run.status, 0, run.stderr)
  return (JSON.parse(run.stdout) as { findings: Finding[] }).findings.map((one) => one.file)
}

void test('RL-dfe9: a Memory or Knowledge class outside app/ is refused, and inside app/ passes', () => {
  const outside = ['memory/CustomerNotes.ts', 'knowledge/Policies.ts']
  assert.deepEqual(underApp('fail', outside), outside)
  const inside = ['app/support/memory/CustomerNotes.ts', 'app/support/knowledge/Policies.ts']
  assert.deepEqual(underApp('pass', inside), [])
})
