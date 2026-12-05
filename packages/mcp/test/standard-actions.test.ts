import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkOf, type ListedTool, type Recorded } from '@baori/contract/mcp-standard'

import { conformanceProblems, RULES, type Snapshot } from '../src/index.ts'
import { hintsOf } from '../src/tools/define.ts'

const repo = join(import.meta.dirname, '../../..')
const doc = readFileSync(join(repo, 'docs/design/mcp-tool-standard.md'), 'utf8')

type HintKey = 'readOnlyHint' | 'destructiveHint' | 'idempotentHint' | 'openWorldHint'
type WordHints = Partial<Record<HintKey | 'kind', string | boolean>>

/** One plain-words phrase of the doc's Hints column as the hint it fixes; a conditional phrase fixes none. */
function phraseOf(phrase: string): Partial<Record<HintKey, boolean>> {
  const fixed: readonly [RegExp, HintKey, boolean][] = [
    [/^not read only$/u, 'readOnlyHint', false],
    [/^read only$/u, 'readOnlyHint', true],
    [/^not destructive$/u, 'destructiveHint', false],
    [/^destructive$/u, 'destructiveHint', true],
    [/^not idempotent$/u, 'idempotentHint', false],
    [/^idempotent\b/u, 'idempotentHint', true],
    [/^not open world$/u, 'openWorldHint', false],
    [/^open world$/u, 'openWorldHint', true],
  ]
  const found = fixed.find(([pattern]) => pattern.test(phrase))
  if (found !== undefined) return { [found[1]]: found[2] }
  if (phrase.startsWith('destructive when ')) return {}
  throw new Error(`The Hints phrase "${phrase}" is not one the test knows; add it to phraseOf.`)
}

/** The doc's Action words table: each word with its kind and the hints its plain words fix. */
function docActions(text: string): Record<string, WordHints> {
  const table = text.slice(
    text.indexOf('### Action words'),
    text.indexOf('`openWorldHint` is true'),
  )
  const words: Record<string, WordHints> = {}
  for (const line of table.split('\n')) {
    const cells = /^\| `([a-z]+)` +\| ([^|]+?) +\| ([^|]+?) +\|$/u.exec(line)
    if (cells === null) continue
    const [, word = '', kind = '', hints = ''] = cells
    const fixed = Object.assign({}, ...hints.split(/[,;] /u).map(phraseOf)) as Partial<
      Record<HintKey, boolean>
    >
    words[word] = { kind, ...fixed }
  }
  return words
}

/** Every difference between the doc's action words and a rules.json actions map, both ways. */
function actionDifferences(
  fromDoc: Readonly<Record<string, WordHints>>,
  fromRules: Readonly<Record<string, object>>,
): string[] {
  const words = new Set([...Object.keys(fromDoc), ...Object.keys(fromRules)])
  return [...words].flatMap((word) => {
    const left = fromDoc[word]
    const right = fromRules[word] as WordHints | undefined
    if (left === undefined) return [`${word} is in rules.json only`]
    if (right === undefined) return [`${word} is in the doc only`]
    const keys = new Set([...Object.keys(left), ...Object.keys(right)]) as Set<keyof WordHints>
    return [...keys]
      .filter((key) => left[key] !== right[key])
      .map((key) => `${word} ${key} differs`)
  })
}

const submitTool = (annotations: Readonly<Record<string, unknown>> = {}): ListedTool => ({
  name: 'release_submit',
  title: 'Send a release record',
  description: 'Sends a release record to Egret. It signs nothing.',
  inputSchema: { type: 'object', properties: {}, additionalProperties: false },
  outputSchema: { type: 'object' },
  annotations: {
    readOnlyHint: false,
    destructiveHint: false,
    idempotentHint: true,
    openWorldHint: true,
    ...annotations,
  },
})

const readTool = (openWorldHint: boolean): ListedTool => ({
  ...submitTool(),
  name: 'project_status',
  annotations: { readOnlyHint: true, destructiveHint: false, idempotentHint: true, openWorldHint },
})

const standIn = (tool: ListedTool, results: readonly Recorded[] = []): Snapshot => ({
  revision: '2025-06-18',
  otherRevision: { requested: '2024-11-05', answered: '2025-06-18' },
  tools: [tool],
  toolsPaged: true,
  results,
  badCursor: { 'tools/list': 'cursor_invalid' },
})

// @obligation AC-1 MS-10
void test('AC-1 (MS-10): the doc action words and rules.json actions hold the same verbs with the same hints', () => {
  const fromDoc = docActions(doc)
  assert.ok(Object.keys(fromDoc).includes('submit'))
  assert.deepEqual(actionDifferences(fromDoc, RULES.actions), [])
})

// @obligation AC-1 MS-10
void test('AC-1 (MS-10): a verb missing on either side or one hint differing fails the comparison', () => {
  const fromDoc = docActions(doc)
  const { submit, ...withoutSubmit } = RULES.actions
  assert.deepEqual(actionDifferences(fromDoc, withoutSubmit), ['submit is in the doc only'])
  const { open, ...docWithoutOpen } = fromDoc
  assert.ok(open !== undefined)
  assert.deepEqual(actionDifferences(docWithoutOpen, RULES.actions), ['open is in rules.json only'])
  const changed = { ...RULES.actions, submit: { ...submit, openWorldHint: false } }
  assert.deepEqual(actionDifferences(fromDoc, changed), ['submit openWorldHint differs'])
  assert.throws(() => phraseOf('sometimes open'), /phraseOf/u)
})

// @obligation AC-2
void test('AC-2: submit is not read only, not destructive, idempotent and open world, and only submit names openWorldHint', () => {
  assert.deepEqual(RULES.actions.submit, {
    kind: 'write, sends a record, signs nothing',
    readOnlyHint: false,
    destructiveHint: false,
    idempotentHint: true,
    openWorldHint: true,
  })
  const naming = Object.entries(RULES.actions).filter(([, word]) => 'openWorldHint' in word)
  assert.deepEqual(
    naming.map(([name]) => name),
    ['submit'],
  )
})

// @obligation AC-3
void test('AC-3: hintsOf takes openWorldHint from the tool unless the verb fixes it, and a submit tool is open world', () => {
  assert.equal(hintsOf('docs_search', true).openWorldHint, true)
  assert.equal(hintsOf('docs_search', false).openWorldHint, false)
  assert.equal(hintsOf('docs_search').openWorldHint, false)
  assert.deepEqual(hintsOf('release_submit'), {
    readOnlyHint: false,
    destructiveHint: false,
    idempotentHint: true,
    openWorldHint: true,
  })
  assert.equal(hintsOf('release_submit', false).openWorldHint, true)
})

for (const [hint, wrong] of [
  ['readOnlyHint', true],
  ['destructiveHint', true],
  ['idempotentHint', false],
  ['openWorldHint', false],
] as const) {
  // @obligation AC-4 MS-11
  void test(`AC-4 (MS-11): a submit tool with ${hint} ${String(wrong)} gets one one-action problem for that hint`, () => {
    const problems = conformanceProblems(standIn(submitTool({ [hint]: wrong })))
    assert.deepEqual(problems, [
      {
        rule: 'one-action',
        tool: 'release_submit',
        message: `${hint} does not agree with the action word`,
      },
    ])
  })
}

// @obligation AC-5
void test('AC-5: a verb that leaves openWorldHint unset draws no openWorld problem with either value', () => {
  for (const openWorld of [true, false]) {
    const problems = conformanceProblems(standIn(readTool(openWorld)))
    assert.deepEqual(problems, [], String(openWorld))
  }
})

// @obligation AC-6 MS-12
void test('AC-6 (MS-12): a submit result with a signature or an envelope fails propose-only, a clean one passes', () => {
  const rulesFor = (structuredContent: Readonly<Record<string, unknown>>): string[] =>
    conformanceProblems(standIn(submitTool(), [{ tool: 'release_submit', structuredContent }])).map(
      (one) => one.rule,
    )
  assert.deepEqual(rulesFor({ submission: 'sub-1', signature: 'x' }), ['propose-only'])
  assert.deepEqual(rulesFor({ submission: { envelope: { payload: 'x' } } }), ['propose-only'])
  assert.deepEqual(rulesFor({ submission: 'sub-1' }), [])
})

// @obligation AC-7
void test('AC-7: the propose-only rule names exactly propose and submit as its write actions', () => {
  assert.deepEqual(checkOf('propose-only').write_actions, ['propose', 'submit'])
})

// @obligation AC-9 MS-13
void test('AC-9 (MS-13): a stand-in release_submit with the submit hints and a clean result has zero problems', () => {
  const recorded = { tool: 'release_submit', structuredContent: { submission: 'sub-1' } }
  assert.deepEqual(conformanceProblems(standIn(submitTool(), [recorded])), [])
})
