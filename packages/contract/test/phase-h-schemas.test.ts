import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  brainGroups,
  checkBrain,
  checkConnector,
  checkEvent,
  checkLearning,
  checkLearningRecord,
  checkLearningSettings,
  checkMemoryCall,
  checkPassage,
  checkPicture,
  checkPictureRecord,
  checkUsage,
  customEventNames,
  explain,
  learningRecords,
  pictureRecords,
  schemaIds,
  schemas,
  schemaVersions,
  sha256Of,
  type Checked,
} from '../src/index.js'

const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const json = (path: string): Record<string, unknown> =>
  JSON.parse(read(path)) as Record<string, unknown>

const passes = <T>(result: Checked<T>, what: string): void => {
  assert.ok(result.ok, result.ok ? '' : `${what}: ${explain(result.problems)}`)
}

const lines = (path: string): string[] => read(path).trim().split('\n')

const records = json('examples/learning/records.json')
const evidence = records.evidence as Record<string, unknown>

const learnedRecord = (learning: Record<string, unknown>): Record<string, unknown> => {
  const line = read('examples/memory/wire.jsonl')
    .split('\n')
    .find((one) => one.includes('"envelope"'))
  const message = JSON.parse(line ?? '{}') as {
    record: { body: { envelope: Record<string, unknown> } }
  }
  message.record.body.envelope.learning = learning
  return message
}

const learned = {
  state: 'approved',
  origin: 'learned',
  lesson: 'L-01M8060G649MCC6D3P4213JQZP',
  evidence: ['approvers changed the refund in 3 runs'],
  approvedBy: 'owner',
  entryVersion: 4,
}

// @obligation AC-4
void test('AC-4: phase H schemas and examples validate', () => {
  for (const name of learningRecords) passes(checkLearning(name, records[name]), name)
  for (const name of pictureRecords)
    passes(checkPicture(name, json('examples/brain/picture.json')[name]), name)
  passes(checkLearningRecord(records.lesson), 'any learning record')
  passes(checkPictureRecord(json('examples/brain/picture.json').thing), 'any picture record')
  passes(checkLearningSettings(json('examples/learning/learning.json')), 'learning.json')
  passes(checkBrain(json('examples/brain/brain.json')), 'brain.json')
  passes(checkUsage(json('examples/usage/usage.json')), 'usage.json')
  passes(checkConnector(json('examples/connectors/connector-document-home.json')), 'documentHome')
  assert.equal(schemaVersions['events.json']?.version, '1.1.0')
  assert.equal(schemaVersions['events.json'].sha256, sha256Of(read('schema/events.json')))
  assert.equal(customEventNames.length, 48)
  assert.equal(brainGroups.length, 8)
  for (const name of ['learning', 'learningSettings', 'brain', 'picture', 'usage'] as const)
    assert.equal(schemaIds[name], (schemas[name] as { $id: string }).$id)
})

// @obligation AC-4
void test('AC-4: every line of the phase H example logs validates', () => {
  for (const line of lines('examples/learning/events.jsonl'))
    passes(checkEvent(JSON.parse(line)), line)
  for (const line of lines('examples/learning/lessons.jsonl'))
    passes(checkLearning('lesson', JSON.parse(line)), line)
  for (const line of lines('examples/learning/signals.jsonl'))
    passes(checkLearning('signal', JSON.parse(line)), line)
  for (const line of lines('examples/learning/schedules.jsonl'))
    passes(checkLearningSettings(JSON.parse(line)), line)
})

// @obligation AC-4
void test('AC-4: a learned learning block without lesson, evidence or approvedBy is refused', () => {
  passes(checkMemoryCall(learnedRecord(learned)), 'a learned memory record')
  passes(checkMemoryCall(learnedRecord({ state: 'waiting', origin: 'run' })), 'a waiting record')
  passes(checkMemoryCall(learnedRecord({ state: 'approved', origin: 'person' })), 'a correction')
  const passage = json('examples/knowledge/passage.json')
  passes(checkPassage({ ...passage, learning: learned }), 'a learned passage')
  for (const field of ['lesson', 'evidence', 'approvedBy'] as const) {
    const torn = Object.fromEntries(Object.entries(learned).filter(([key]) => key !== field))
    assert.equal(checkMemoryCall(learnedRecord(torn)).ok, false, `a learned block without ${field}`)
    assert.equal(
      checkPassage({ ...passage, learning: torn }).ok,
      false,
      `a passage without ${field}`,
    )
  }
  assert.equal(checkMemoryCall(learnedRecord({ state: 'approved' })).ok, false, 'no origin')
  assert.equal(
    checkUsage({ ...json('examples/usage/usage.json'), memory: { home: 'docs' } }).ok,
    false,
  )
})

// @obligation AC-4
void test('AC-4: src/types.ts matches a fresh generation', () => {
  const before = read('src/types.ts')
  const script = new URL('../scripts/generate-types.ts', import.meta.url).pathname
  execFileSync(process.execPath, ['--import', 'tsx', script], { stdio: 'ignore' })
  assert.equal(read('src/types.ts'), before, 'src/types.ts is stale; run npm run generate')
})

// @obligation AC-5
void test('AC-5: evidence holds no person', () => {
  passes(checkLearning('evidence', evidence), 'evidence')
  for (const extra of [{ approver: 'Sara Lee' }, { people: ['sara@example.com'] }, { by: 'sara' }])
    assert.equal(
      checkLearning('evidence', { ...evidence, ...extra }).ok,
      false,
      JSON.stringify(extra),
    )
  const named = { ...evidence, roles: [{ role: 'approver', people: 1, name: 'Sara Lee' }] }
  assert.equal(checkLearning('evidence', named).ok, false, 'a role naming its person')
  const counted = { ...evidence, roles: [{ role: 'approver', people: 0 }] }
  assert.equal(checkLearning('evidence', counted).ok, false, 'a role with no people')
  const card = { ...(records.proposalCard as Record<string, unknown>), approver: 'Sara Lee' }
  assert.equal(checkLearning('proposalCard', card).ok, false, 'a card naming a person')
})
