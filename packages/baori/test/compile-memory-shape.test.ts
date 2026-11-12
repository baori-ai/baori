import assert from 'node:assert/strict'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { BuildError, type CatalogCode } from '../src/index.js'
import { allGrants, memoryDeskProject, usualFlow } from './cases/memory-support.js'

const notesFile = 'app/support/memory/CustomerNotes.ts'
const recordFile = '.baori/memory/customer-notes.json'

async function refusal(run: Promise<unknown>, code: CatalogCode): Promise<string> {
  try {
    await run
  } catch (error) {
    assert.ok(error instanceof BuildError, String(error))
    assert.equal(error.code, code, error.message)
    return error.message
  }
  return assert.fail(`the build did not refuse with ${code}`)
}

async function withProject(
  body: (root: string, edit: (from: string, to: string) => void) => Promise<void>,
): Promise<void> {
  const project = memoryDeskProject({ flow: usualFlow, ...allGrants })
  const edit = (from: string, to: string): void => {
    const file = join(project.root, notesFile)
    const text = readFileSync(file, 'utf8')
    assert.ok(text.includes(from), `the class holds ${from}`)
    writeFileSync(file, text.replace(from, to))
  }
  try {
    await body(project.root, edit)
  } finally {
    project.drop()
  }
}

const build = (root: string): ReturnType<typeof compileWithWarnings> =>
  compileWithWarnings({ root, agent: 'desk' })

void test('FR-17: the first build writes the accepted shape to .baori/memory/<name>.json', async () => {
  await withProject(async (root) => {
    await build(root)
    const record = JSON.parse(readFileSync(join(root, recordFile), 'utf8')) as {
      memory: string
      shape: { properties: Record<string, unknown> }
    }
    assert.equal(record.memory, 'customer-notes')
    assert.deepEqual(Object.keys(record.shape.properties), ['lastTopic', 'contacts', 'topics'])
  })
})

void test('AC-22: a shape that renames a field stops the build until the memory has a new name', async () => {
  await withProject(async (root, edit) => {
    await build(root)
    edit('topics:', 'themes:')
    const message = await refusal(build(root), 'memory-shape-changed')
    assert.match(
      message,
      /^\.baori\/memory\/customer-notes\.json keeps topics of customer-notes as "array" of "string", but the class now has no topics\. Shapes only grow/,
    )
    assert.match(message, /give the memory a new name to start a new record\.$/)
  })
})

void test('AC-22: a shape that retypes a field stops the build with a sentence', async () => {
  await withProject(async (root, edit) => {
    await build(root)
    edit('z.string().max(200).optional()', 'z.number().optional()')
    const message = await refusal(build(root), 'memory-shape-changed')
    assert.match(
      message,
      /keeps lastTopic of customer-notes as "string", but the class now has lastTopic as "number"/,
    )
  })
})

void test('FR-17: a shape that grows by an optional field builds and the record grows with it', async () => {
  await withProject(async (root, edit) => {
    await build(root)
    edit(
      'contacts: z.number().default(0),',
      'contacts: z.number().default(0), mood: z.enum(["calm", "upset"]).optional(),',
    )
    await build(root)
    assert.match(readFileSync(join(root, recordFile), 'utf8'), /"mood"/)
  })
})

void test('FR-17: a new field that is neither optional nor defaulted fails the build', async () => {
  await withProject(async (root, edit) => {
    edit('contacts: z.number().default(0),', 'contacts: z.number().default(0), mood: z.boolean(),')
    const message = await refusal(build(root), 'memory-field-required')
    assert.match(message, /^CustomerNotes has the field mood with no default and not optional/)
    assert.equal(existsSync(join(root, recordFile)), false)
  })
})

void test('FR-17: a free-text field with no maximum length fails the build, a list of text included', async () => {
  await withProject(async (root, edit) => {
    edit('z.string().max(200).optional()', 'z.string().optional()')
    assert.match(
      await refusal(build(root), 'memory-free-text'),
      /^CustomerNotes keeps lastTopic as free text with no length limit/,
    )
  })
  await withProject(async (root, edit) => {
    edit('z.array(z.string().max(40))', 'z.array(z.string())')
    assert.match(await refusal(build(root), 'memory-free-text'), /keeps topics as free text/)
  })
})

void test('FR-37: a memory or knowledge class with no purpose sentence fails the build', async () => {
  await withProject(async (root, edit) => {
    edit("override readonly purpose = 'Knows a returning customer.'", '')
    assert.match(await refusal(build(root), 'store-no-purpose'), /^CustomerNotes has no purpose\./)
  })
  await withProject(async (root) => {
    const file = join(root, 'app/support/knowledge/Policies.ts')
    const text = readFileSync(file, 'utf8').replace(
      "override readonly purpose = 'Answers from what the shop wrote down.'",
      '',
    )
    writeFileSync(file, text)
    assert.match(await refusal(build(root), 'store-no-purpose'), /^Policies has no purpose\./)
  })
})

void test('FR-17: a shape record that cannot be read stops the build', async () => {
  await withProject(async (root) => {
    await build(root)
    writeFileSync(join(root, recordFile), '{ broken')
    assert.match(
      await refusal(build(root), 'memory-record-unreadable'),
      /is not a shape record Baori can read/,
    )
  })
})
