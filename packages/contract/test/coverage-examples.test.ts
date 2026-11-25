import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { parse as parseYaml } from 'yaml'
import {
  checkApprovalStatement,
  checkAttackLibrary,
  checkBaoriState,
  checkCaseFile,
  checkCaseTest,
  checkEraseRequest,
  checkPeopleMap,
  checkProject,
  checkSignerReply,
  checkSignerRequest,
  checkEvent,
  checkManifest,
  checkPlan,
  checkReceipt,
  checkRelease,
  checkTrustPolicy,
  contractSchemas,
  explain,
  schemas,
  type Checked,
} from '../src/index.js'
import { commonChecker } from '../src/pinning/fixtures.js'

const here = dirname(fileURLToPath(import.meta.url))
const examples = join(here, '..', 'examples')
const coverage = join(examples, 'coverage')
const read = (name: string): string => readFileSync(join(coverage, name), 'utf8')
const agentFiles = readdirSync(coverage).filter((name) => name.endsWith('.yaml'))

const isRecord = (node: unknown): node is Record<string, unknown> =>
  typeof node === 'object' && node !== null

const scalarsOf = (node: unknown, seen: Set<unknown>): Set<unknown> => {
  if (isRecord(node)) Object.values(node).forEach((child) => scalarsOf(child, seen))
  else seen.add(node)
  return seen
}

const parsedExamples = (folder: string): unknown[] =>
  readdirSync(folder, { withFileTypes: true }).flatMap((entry) => {
    const path = join(entry.parentPath, entry.name)
    if (entry.isDirectory()) return parsedExamples(path)
    const text = readFileSync(path, 'utf8')
    if (entry.name.endsWith('.jsonl')) {
      return text
        .trim()
        .split('\n')
        .map((line) => JSON.parse(line) as unknown)
    }
    if (entry.name.endsWith('.json')) return [JSON.parse(text) as unknown]
    if (entry.name.endsWith('.yaml')) return [parseYaml(text) as unknown]
    return []
  })

const enumValues = (node: unknown, found: Set<unknown>): Set<unknown> => {
  if (!isRecord(node)) return found
  for (const [key, value] of Object.entries(node)) {
    if (key === 'enum' && Array.isArray(value)) value.forEach((item) => found.add(item))
    else enumValues(value, found)
  }
  return found
}

const stepKinds = (): string[] =>
  Object.values(schemas.plan.$defs as Record<string, Record<string, unknown>>).flatMap((schema) => {
    const kind = (schema.properties as Record<string, { const?: string }> | undefined)?.kind?.const
    return kind === undefined ? [] : [kind]
  })

void test('AC-18: the coverage plan is a valid plan', () => {
  const result = checkPlan(JSON.parse(read('plan.json')))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('AC-18: every coverage manifest is valid', () => {
  assert.equal(agentFiles.length, 3)
  for (const name of agentFiles) {
    const result = checkManifest(parseYaml(read(name)))
    assert.ok(result.ok, result.ok ? '' : `${name}: ${explain(result.problems)}`)
  }
})

void test('AC-18: every coverage event is valid and each run counts from one', () => {
  const seqByRun = new Map<string, number>()
  for (const line of read('events.jsonl').trim().split('\n')) {
    const event = JSON.parse(line) as { runId: string; seq: number }
    const result = checkEvent(event)
    assert.ok(result.ok, result.ok ? '' : `${line}: ${explain(result.problems)}`)
    assert.equal(event.seq, (seqByRun.get(event.runId) ?? 0) + 1)
    seqByRun.set(event.runId, event.seq)
  }
})

void test('AC-18: every schema enum value and step kind occurs in an example', () => {
  const seen = scalarsOf(parsedExamples(examples), new Set())
  const wanted = new Set<unknown>(stepKinds())
  for (const schema of [...Object.values(schemas), ...Object.values(contractSchemas)]) {
    enumValues(schema, wanted)
  }
  assert.deepEqual(
    [...wanted].filter((value) => !seen.has(value)),
    [],
  )
})

const newContractCheckers: Record<string, (value: unknown) => Checked<unknown>> = {
  release: checkRelease,
  'trust-policy': checkTrustPolicy,
  state: checkBaoriState,
  case: checkCaseFile,
  receipt: checkReceipt,
  'approval-statement': checkApprovalStatement,
  'case-test': checkCaseTest,
  'attack-library': checkAttackLibrary,
  'signer-helper': (value) => {
    const request = checkSignerRequest(value)
    return request.ok ? request : checkSignerReply(value)
  },
  project: checkProject,
  'people-map': checkPeopleMap,
  'erase-request': checkEraseRequest,
}

void test('AC-18: every example of the new contracts is a valid writer document', () => {
  for (const [folder, check] of Object.entries(newContractCheckers)) {
    const names = readdirSync(join(examples, folder)).filter((name) => name.endsWith('.json'))
    assert.ok(names.length > 0, folder)
    for (const name of names) {
      const result = check(JSON.parse(readFileSync(join(examples, folder, name), 'utf8')))
      assert.ok(result.ok, result.ok ? '' : `${folder}/${name}: ${explain(result.problems)}`)
    }
  }
})

void test('AC-18: every common building block example is valid under its definition', () => {
  const entries = JSON.parse(readFileSync(join(examples, 'common', 'signing.json'), 'utf8')) as {
    def: string
    value: unknown
  }[]
  for (const { def, value } of entries) {
    assert.ok(commonChecker(def, 'writer')(value), `${def}: ${JSON.stringify(value).slice(0, 80)}`)
  }
})
