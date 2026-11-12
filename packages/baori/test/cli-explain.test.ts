import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { paragraphOf } from '../src/cli/explain-command.js'
import { main } from '../src/cli/main.js'

const resolver = createRequire(import.meta.url)
const example = readFileSync(resolver.resolve('@baori/contract/examples/refund/plan.json'), 'utf8')
const folders: string[] = []
after(() => {
  for (const folder of folders) rmSync(folder, { recursive: true, force: true })
})

const projectWith = (plans: Record<string, string>): string => {
  const root = mkdtempSync(join(tmpdir(), 'baori-explain-'))
  folders.push(root)
  mkdirSync(join(root, '.baori/plans'), { recursive: true })
  for (const [name, text] of Object.entries(plans)) {
    writeFileSync(join(root, '.baori/plans', name), text)
  }
  return root
}

const run = async (root: string, args: string[]) => {
  const out: string[] = []
  const err: string[] = []
  const code = await main(args, {
    cwd: root,
    out: (line: string) => out.push(line),
    err: (line: string) => err.push(line),
  })
  return { code, out, err }
}

void test('AC-35: it prints the sentences in flow order as one paragraph and exits 0', async () => {
  const { code, out } = await run(projectWith({ 'refund.json': example }), ['explain', 'refund'])
  assert.equal(code, 0)
  assert.equal(out.length, 1)
  assert.ok(
    (out[0] ?? '').startsWith(
      'Recall customer notes. Search policies. Classify the ticket. Stop unless type is refund',
    ),
  )
  assert.ok((out[0] ?? '').includes('Tell the team.'))
})

void test('AC-35: no plan names baori build and exits 1', async () => {
  const { code, err } = await run(projectWith({}), ['explain', 'refund'])
  assert.equal(code, 1)
  assert.match(err[0] ?? '', /Run baori build first/)
  const bare = mkdtempSync(join(tmpdir(), 'baori-explain-'))
  folders.push(bare)
  assert.equal((await run(bare, ['explain', 'refund'])).code, 1)
})

void test('AC-35: an unknown agent names the known ones and exits 1', async () => {
  const root = projectWith({
    'refund.json': example,
    'fraud.json': example,
    '.x.json': '',
    'n.txt': '',
  })
  const { code, err } = await run(root, ['explain', 'nobody'])
  assert.equal(code, 1)
  assert.match(err[0] ?? '', /The built agents are fraud, refund\./)
})

void test('AC-35: a bad plan file names the file and exits 1', async () => {
  for (const text of ['{nope', '{"plan":1}']) {
    const { code, err } = await run(projectWith({ 'refund.json': text }), ['explain', 'refund'])
    assert.equal(code, 1)
    assert.match(err[0] ?? '', /\.baori\/plans\/refund\.json is not a plan/)
  }
})

void test('AC-35: it takes one agent name and no flag', async () => {
  const root = projectWith({ 'refund.json': example })
  for (const args of [['explain'], ['explain', '--json'], ['explain', 'a', 'b']]) {
    const { code, err } = await run(root, args)
    assert.equal(code, 1)
    assert.match(err[0] ?? '', /baori explain takes one agent name/)
  }
})

void test('AC-35: a step with no title reads as such and no sentence is composed', () => {
  const steps = [{ id: 'x', kind: 'code', step: 'x' }] as never
  assert.equal(paragraphOf({ steps }), 'A step with no sentence.')
})

for (const [what, text] of [
  ['null', 'null'],
  ['a null step', '{"steps":[null]}'],
] as const) {
  void test(`AC-35: a plan file holding ${what} names the file and exits 1`, async () => {
    const { code, out, err } = await run(projectWith({ 'refund.json': text }), [
      'explain',
      'refund',
    ])
    assert.equal(code, 1)
    assert.deepEqual(out, [])
    assert.match(err.join(' '), /\.baori\/plans\/refund\.json/)
  })
}
