import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkEvent, customEventNames, schemas } from '../packages/contract/src/index.js'

type Fields = Record<string, unknown>

const root = fileURLToPath(new URL('..', import.meta.url))
const proof = 'TestTheCheckAgreesWithAjvOnTheCorpus'
const sample = join(root, 'runtime/internal/schema/schematest/testdata/agreement.jsonl')
const head = { timestamp: 1, runId: 'r' }
const step = { id: 'a', path: 'a', kind: 'tool' }
const wrongValues: readonly unknown[] = [1, 'x', null, true, {}, []]

const typesTheStreamsLack: readonly Fields[] = [
  { type: 'RUN_ERROR', ...head, message: 'm', code: 'c', step },
  { type: 'TEXT_MESSAGE_START', ...head, messageId: 'm', role: 'assistant' },
  { type: 'TEXT_MESSAGE_CONTENT', ...head, messageId: 'm', delta: 'd' },
  { type: 'TEXT_MESSAGE_END', ...head, messageId: 'm' },
  { type: 'STATE_SNAPSHOT', ...head, snapshot: { any: 1 } },
]

const streamEvents = (name: string): Fields[] =>
  readFileSync(join(root, 'packages/contract/examples/refund', name), 'utf8')
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line) as Fields)

const objectsAt = (value: unknown, key: string): Fields[] => {
  if (typeof value !== 'object' || value === null) return []
  const held = (Array.isArray(value) ? value : Object.values(value)) as unknown[]
  const here = !Array.isArray(value) && key in value ? [value as Fields] : []
  return [...here, ...held.flatMap((one) => objectsAt(one, key))]
}

const fieldNames = (): string[] => {
  const properties = objectsAt(schemas.events, 'properties').map((one) => one.properties as Fields)
  return [...new Set(properties.flatMap((one) => Object.keys(one)))]
}

function* mutationsOf(event: Fields, fields: readonly string[]): Generator<Fields> {
  for (const field of fields) if (!(field in event)) yield { ...event, [field]: 'x' }
  yield { ...event, unknownField: 1 }
  for (const field of Object.keys(event)) {
    const rest = { ...event }
    Reflect.deleteProperty(rest, field)
    yield rest
    for (const wrong of wrongValues) yield { ...event, [field]: wrong }
  }
}

function* corpus(): Generator<Fields> {
  const fields = fieldNames()
  const bases = [
    ...streamEvents('events.jsonl'),
    ...streamEvents('events-expired.jsonl'),
    ...typesTheStreamsLack,
  ]
  for (const event of bases) {
    yield event
    yield* mutationsOf(event, fields)
    if (event.type !== 'CUSTOM') continue
    for (const name of customEventNames) yield { ...event, name }
    for (const value of mutationsOf(event.value as Fields, fields)) yield { ...event, value }
  }
}

void test('the sample the Go test reads on its own holds the verdicts of ajv', () => {
  const lines = readFileSync(sample, 'utf8').trim().split('\n')
  assert.ok(lines.length >= 50, `only ${String(lines.length)} lines`)
  for (const line of lines) {
    const { event, valid } = JSON.parse(line) as { event: unknown; valid: boolean }
    assert.equal(checkEvent(event).ok, valid, line)
  }
})

void test('the event check of the Go tests agrees with ajv on every mutated event', () => {
  const seen = new Set<string>()
  const verdicts = { valid: 0, refused: 0 }
  const lines: string[] = []
  for (const event of corpus()) {
    const text = JSON.stringify(event)
    if (seen.has(text)) continue
    seen.add(text)
    const { ok } = checkEvent(event)
    verdicts[ok ? 'valid' : 'refused'] += 1
    lines.push(`{"valid":${String(ok)},"event":${text}}`)
  }
  assert.ok(lines.length > 5000, `only ${String(lines.length)} events`)
  assert.ok(verdicts.valid > 100, `only ${String(verdicts.valid)} valid`)
  assert.ok(verdicts.refused > 1000, `only ${String(verdicts.refused)} refused`)
  const folder = mkdtempSync(join(tmpdir(), 'baori-corpus-'))
  const file = join(folder, 'corpus.jsonl')
  writeFileSync(file, lines.join('\n'))
  const args = ['test', '-count=1', '-v', '-run', `^${proof}$`, './internal/schema/schematest']
  const done = spawnSync('go', args, {
    cwd: join(root, 'runtime'),
    env: { ...process.env, BAORI_EVENT_CORPUS: file },
    encoding: 'utf8',
    maxBuffer: 2 ** 28,
  })
  rmSync(folder, { recursive: true, force: true })
  assert.equal(done.status, 0, done.stdout.slice(0, 4000))
  assert.match(done.stdout, new RegExp(`--- PASS: ${proof}`))
  process.stdout.write(`# ${String(lines.length)} events, ${JSON.stringify(verdicts)}\n`)
})
