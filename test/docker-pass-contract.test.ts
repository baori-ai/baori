import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkEnvironments, checkValue } from '../packages/contract/src/index.js'
import { goProofs } from './go-proofs/runner.js'

// Docker pass fixes of the contract (A-14, P5-02) and the keyless one-of match (A-13).

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const readJson = (path: string): unknown => JSON.parse(readFileSync(join(root, path), 'utf8'))

interface PinnedTool {
  name: string
  input: Record<string, unknown>
}

const pinnedTools = (connection: string): PinnedTool[] =>
  (readJson(`packages/connector-${connection}/pinned.json`) as { tools: PinnedTool[] }).tools

const toolOf = (connection: string, name: string): PinnedTool => {
  const found = pinnedTools(connection).find((tool) => tool.name === name)
  assert.ok(found, `${connection} pins ${name}`)
  return found
}

// @obligation AC-501
void test('AC-501: an environments file with an unknown key colour is refused naming colour', () => {
  const sample = readJson(
    'packages/contract/conformance/environments/pass/branches-and-tags.json',
  ) as object
  assert.ok(checkEnvironments(sample).ok)
  const result = checkEnvironments({ ...sample, colour: 'blue' })
  assert.deepEqual(result.ok ? [] : result.problems, [
    { path: '/', message: 'must NOT have additional property colour' },
  ])
})

// @obligation AC-503
void test('AC-503: every pinned Jira and Linear tool input schema is draft-07 and checks through checkValue', () => {
  for (const connection of ['jira', 'linear']) {
    for (const tool of pinnedTools(connection)) {
      assert.equal(
        tool.input.$schema,
        'http://json-schema.org/draft-07/schema#',
        `${connection} ${tool.name}`,
      )
      const unreadable = checkValue(tool.input, 'not an object')
      assert.ok(
        !unreadable.ok &&
          unreadable.problems.every((problem) => !problem.message.includes('cannot be read')),
        `${connection} ${tool.name} compiles`,
      )
    }
  }
})

// @obligation AC-503
void test('AC-503: a pinned Linear create_issue input passes and a wrong one is refused, the pin unchanged', () => {
  const tool = toolOf('linear', 'create_issue')
  const bytes = JSON.stringify(tool.input)
  assert.ok(checkValue(tool.input, { title: 'Broken login', team: 'ENG', priority: 2 }).ok)
  const missing = checkValue(tool.input, { title: 'Broken login' })
  assert.equal(missing.ok, false)
  const extra = checkValue(tool.input, { title: 'Broken login', team: 'ENG', colour: 'blue' })
  assert.deepEqual(extra.ok ? [] : extra.problems, [
    { path: '/', message: 'must NOT have additional property colour' },
  ])
  assert.equal(JSON.stringify(tool.input), bytes)
})

// @obligation AC-503
void test('AC-503: pinned Jira get and search inputs pass and wrong ones are refused', () => {
  const get = toolOf('jira', 'getJiraIssue').input
  assert.ok(checkValue(get, { cloudId: 'c1', issueIdOrKey: 'PROJ-1', fields: ['summary'] }).ok)
  assert.equal(checkValue(get, { cloudId: 'c1' }).ok, false)
  assert.equal(checkValue(get, { cloudId: 'c1', issueIdOrKey: 7 }).ok, false)
  const search = toolOf('jira', 'searchJiraIssuesUsingJql').input
  assert.ok(checkValue(search, { cloudId: 'c1', jql: 'project = PROJ', maxResults: 10 }).ok)
  assert.equal(
    checkValue(search, { cloudId: 'c1', jql: 'project = PROJ', maxResults: 'ten' }).ok,
    false,
  )
})

/** The Go tests that prove each criterion, keyed by the criterion and what it proves; one go test run. */
goProofs({
  // @obligation AC-504
  'AC-504: a Build Trigger on the one-of list matches and the ref compares exactly': [
    'internal/dsse/keyless/TestAC504ABuildTriggerOnTheListMatchesAndTheRefComparesExactly',
  ],
  // @obligation AC-505
  'AC-505: a Build Trigger off the list or a missing extension is refused identity-mismatch': [
    'internal/dsse/keyless/TestAC505ABuildTriggerOffTheListOrAMissingExtensionIsRefused',
  ],
})
