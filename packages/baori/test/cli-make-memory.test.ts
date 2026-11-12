import assert from 'node:assert/strict'
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { allGrants, memoryDeskFiles, usualFlow } from './cases/memory-support.js'
import { keep } from './cli-support.js'
import { within } from './config-support.js'

const notesFile = 'app/support/memory/CustomerNotes.ts'
const policiesFile = 'app/support/knowledge/Policies.ts'

function deskWithoutClasses(): Record<string, string> {
  const files = memoryDeskFiles({ flow: usualFlow, ...allGrants })
  return Object.fromEntries(
    Object.entries(files).filter(([file]) => file !== notesFile && file !== policiesFile),
  )
}

const pointAtSource = (root: string, file: string): void => {
  const depth = file.split('/').length + 2
  const text = readFileSync(join(root, file), 'utf8')
  writeFileSync(
    join(root, file),
    text.replace(`from 'baori'`, `from '${'../'.repeat(depth)}src/index.js'`),
  )
}

async function refused(args: readonly string[], root: string): Promise<string> {
  const io = keep(root)
  assert.equal(await main(args, io), 1, `${args.join(' ')} was not refused`)
  return io.errors.join('\n')
}

void test('AC-75: make:memory writes a class the desk agent builds with, and prints remember after the reply', () =>
  within(deskWithoutClasses(), async (root) => {
    const io = keep(root)
    assert.equal(await main(['make:memory', 'CustomerNotes', '--module', 'support'], io), 0)
    const text = readFileSync(join(root, notesFile), 'utf8')
    assert.match(
      text,
      /override readonly purpose = 'Keeps what the agent learns about each customer between runs\.'/u,
    )
    assert.match(text, /override readonly keepDays = 365/u)
    assert.match(text, /override readonly subject = 'customer'/u)
    assert.match(text, /lastTopic: z\.string\(\)\.max\(200\)\.optional\(\)/u)
    assert.deepEqual(io.lines, [
      `Wrote CustomerNotes to ${notesFile}. Say its purpose in your own words.`,
      'Recall before the reply and remember after it, so a failed note never fails the reply:',
      '  .recall(CustomerNotes).about((c) => c.input.customerId)',
      '  ...the steps that reply...',
      `  .remember(CustomerNotes).with(() => ({ lastTopic: 'refund' })).increment('contacts').orContinue()`,
      'The customerId must be a trusted field of the input. Grant both in agent.yaml:',
      '  memory: [customer-notes:read, customer-notes:write]',
    ])
    assert.equal(await main(['make:knowledge', 'Policies', '--module', 'support'], keep(root)), 0)
    pointAtSource(root, notesFile)
    pointAtSource(root, policiesFile)
    const compiled = await compileWithWarnings({ root, agent: 'desk' })
    assert.ok(compiled.plan.steps.some((step) => step.kind === 'memory'))
  }))

void test('AC-75: make:knowledge writes the class with purpose and from, and prints the search line', () =>
  within({}, async (root) => {
    const io = keep(root)
    assert.equal(await main(['make:knowledge', 'ReturnRules'], io), 0)
    assert.deepEqual(readFileSync(join(root, 'app/knowledge/ReturnRules.ts'), 'utf8').split('\n'), [
      `import { Knowledge } from 'baori'`,
      '',
      'export class ReturnRules extends Knowledge {',
      `  override readonly purpose = 'Answers from what the business wrote down.'`,
      `  override readonly from = 'knowledge/return-rules'`,
      '}',
      '',
    ])
    assert.deepEqual(io.lines.slice(1), [
      'Put the documents in knowledge/return-rules/ as Markdown with headings, then search before the reply:',
      '  .search(ReturnRules).for((c) => c.input.question)',
      'What a search returns is untrusted. Grant it in agent.yaml:',
      '  knowledge: [return-rules:read]',
    ])
  }))

void test('AC-75: make:memory writes into the folder of the layer asked for', () =>
  within({}, async (root) => {
    await main(['make:memory', 'ShopNotes', '--subject', 'shop-owner'], keep(root))
    await main(['make:memory', 'OrderNotes', '--module', 'sales', '--agent', 'refund'], keep(root))
    assert.deepEqual(readdirSync(join(root, 'app/memory')), ['ShopNotes.ts'])
    assert.deepEqual(readdirSync(join(root, 'app/sales/agents/refund')), ['OrderNotes.ts'])
    assert.match(
      readFileSync(join(root, 'app/memory/ShopNotes.ts'), 'utf8'),
      /about each shop owner between runs/u,
    )
  }))

void test('AC-75: make:memory CustomerMemory is refused with a sentence and writes nothing', () =>
  within({}, async (root) => {
    for (const name of ['CustomerMemory', 'PolicyKnowledge', 'Conversation', 'customer-notes']) {
      assert.equal(
        await refused(['make:memory', name], root),
        `"${name}" cannot be the name of the class. Name it in PascalCase as a noun for what is ` +
          'kept, such as CustomerNotes or Policies, never ending in Memory or Knowledge; the name ' +
          'Conversation is reserved. Nothing was written. Run baori make:memory <Name>.',
      )
    }
    assert.match(await refused(['make:knowledge'], root), /^An empty name cannot be the name/u)
    assert.deepEqual(readdirSync(root), [])
  }))

void test('AC-75: make:memory never writes over a file and refuses flags it does not take', () =>
  within({}, async (root) => {
    await main(['make:memory', 'CustomerNotes'], keep(root))
    assert.equal(
      await refused(['make:memory', 'CustomerNotes'], root),
      'The file app/memory/CustomerNotes.ts is already here, and baori make:memory never writes ' +
        'over one. Nothing was written. Pick another name, or remove the file first.',
    )
    const flags: readonly (readonly [string[], RegExp])[] = [
      [['make:knowledge', 'Policies', '--subject', 'x'], /takes a name and the flags shown/u],
      [['make:memory', 'Notes', 'More'], /takes one name/u],
      [['make:memory', 'Notes', '--agent', 'refund'], /--agent needs the --module/u],
      [['make:memory', 'Notes', '--module', 'Sales'], /each take a name in kebab-case/u],
    ]
    for (const [args, sentence] of flags) assert.match(await refused(args, root), sentence)
  }))

void test('tech debt TD-01M78NVHWRVQ3RBA6HT2H5KF7B: baori knowledge:sync is not a command yet, the guard reads folders in itself', async () => {
  const said = await refused(['knowledge:sync'], process.cwd())
  assert.match(said, /knowledge:sync is not a baori command\./u)
})
