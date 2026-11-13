import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import {
  checkKnowledgeCall,
  checkPassage,
  explain,
  knowledgeCalls,
  knowledgeFormat,
  schemaIds,
  schemas,
} from '../src/index.js'

type Message = Record<string, unknown>
interface Def {
  oneOf?: { $ref: string }[]
  enum?: string[]
  properties?: { call?: { const?: string } }
}

const here = dirname(fileURLToPath(import.meta.url))
const example = (name: string): string =>
  readFileSync(join(here, '..', 'examples', 'knowledge', name), 'utf8')
const lines = (): Message[] =>
  example('wire.jsonl')
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line) as Message)
const passage = (): Message => JSON.parse(example('passage.json')) as Message
const defs = schemas.knowledgeDriver.$defs as Record<string, Def>
const requestCalls = (): string[] =>
  (defs.knowledgeRequest?.oneOf ?? []).map(
    ({ $ref }) => defs[$ref.replace('#/$defs/', '')]?.properties?.call?.const ?? '',
  )
const first = (name: string): Message => {
  const found = lines().find((line) => line.call === name)
  assert.ok(found, name)
  return found
}

void test('AC-66: the knowledge wire has exactly storeDocument, deleteDocument, deleteSubject, searchWords, searchMeaning, listDocuments and count', () => {
  const stores = ['storeDocument', 'deleteDocument', 'deleteSubject']
  const searches = ['searchWords', 'searchMeaning', 'listDocuments', 'count']
  assert.deepEqual([...knowledgeCalls], [...stores, ...searches])
  assert.deepEqual(defs.knowledgeCall?.enum, [...knowledgeCalls])
  assert.deepEqual(requestCalls(), [...knowledgeCalls])
})

void test('AC-66: searchMeaning is optional, declared in the abilities, and words are always there', () => {
  const [fake] = lines()
  assert.deepEqual(fake?.abilities, { words: true, meaning: false })
  const noWords = { ...fake, abilities: { words: false, meaning: true } }
  assert.equal(checkKnowledgeCall(noWords).ok, false)
  assert.equal(checkKnowledgeCall({ ...fake, abilities: { words: true } }).ok, false)
})

void test('FR-11: every example message of the knowledge wire is valid at knowledge: 1', () => {
  assert.equal(knowledgeFormat, 1)
  assert.equal(schemaIds.knowledgeDriver, (schemas.knowledgeDriver as { $id: string }).$id)
  assert.equal(schemaIds.passage, (schemas.passage as { $id: string }).$id)
  for (const line of lines()) {
    const result = checkKnowledgeCall(line)
    assert.ok(result.ok, result.ok ? '' : `${JSON.stringify(line)}: ${explain(result.problems)}`)
  }
  assert.equal(checkKnowledgeCall({ ...first('count'), knowledge: 2 }).ok, false)
  assert.equal(checkKnowledgeCall({ ...first('count'), call: 'searchAll' }).ok, false)
})

void test('FR-10: a passage carries text, address, source, data class, date, version and the untrusted mark', () => {
  const result = checkPassage(passage())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  const fields = ['text', 'address', 'document', 'source', 'dataClass', 'date', 'version']
  for (const field of [...fields, 'untrusted']) {
    const without = { ...passage() }
    Reflect.deleteProperty(without, field)
    assert.equal(checkPassage(without).ok, false, field)
  }
  const noLink = { ...passage(), source: { name: 'knowledge/policies' } }
  assert.equal(checkPassage(noLink).ok, true)
  assert.equal(checkPassage({ ...passage(), source: { name: 'x', link: '' } }).ok, false)
})

void test('FR-10: the untrusted mark of a passage cannot be switched off', () => {
  assert.equal(checkPassage({ ...passage(), untrusted: false }).ok, false)
  assert.equal(checkPassage({ ...passage(), trusted: true }).ok, false)
  const found = first('searchWords')
  const [stored] = (lines()[11]?.passages ?? []) as Message[]
  const off = { knowledge: 1, call: 'searchWords', passages: [{ ...stored, untrusted: false }] }
  assert.equal(checkKnowledgeCall(off).ok, false)
  assert.equal(found.words, 'return worn shoes')
})

void test('FR-12: a stored document names its set, source, document and version, the replace key', () => {
  const store = first('storeDocument') as { document: Message }
  for (const field of ['set', 'source', 'document', 'version', 'passages']) {
    const document = { ...store.document }
    Reflect.deleteProperty(document, field)
    assert.equal(checkKnowledgeCall({ ...store, document }).ok, false, field)
  }
  assert.equal(
    checkKnowledgeCall({ ...store, document: { ...store.document, tenant: 'x' } }).ok,
    false,
  )
})

void test('FR-27: a failed search is its own answer and carries no passages', () => {
  const failed = lines().find((line) => line.call === 'searchWords' && 'error' in line)
  assert.ok(failed)
  assert.equal(checkKnowledgeCall({ ...failed, passages: [] }).ok, false)
})
