import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { BuildError } from '../src/errors/BuildError.js'
import {
  caseFingerprint,
  casePathsOf,
  frozenPath,
  normalisedBytes,
  readFrozen,
} from '../src/seams/case.js'
import { scanKinds } from '../src/seams/scrub.js'

const fixtures = join(import.meta.dirname, '__fixtures__', 'seams')
const pinned = JSON.parse(readFileSync(join(fixtures, 'case-fingerprint.json'), 'utf8')) as {
  file: string
  fingerprint: string
}
const caseText = readFileSync(join(fixtures, pinned.file), 'utf8')
const caseId = 'C-01M89HTRXP29V1Q0SWGP814FR5'
const digest = (fill: string): string => `sha256:${fill.repeat(64)}`

const refusedWith = (code: string, run: () => unknown): string => {
  try {
    run()
  } catch (error) {
    assert.ok(error instanceof BuildError, 'the error is a BuildError')
    assert.equal(error.code, code, error.message)
    return error.message
  }
  return assert.fail(`nothing refused with ${code}`)
}

const frozenRefusal = async (root: string): Promise<string> => {
  try {
    await readFrozen(root)
  } catch (error) {
    assert.ok(error instanceof BuildError, 'the error is a BuildError')
    assert.equal(error.code, 'case-frozen', error.message)
    return error.message
  }
  return assert.fail('readFrozen did not refuse')
}

const projectWith = (frozen?: string): string => {
  const root = mkdtempSync(join(tmpdir(), 'baori-seams-'))
  if (frozen === undefined) return root
  mkdirSync(join(root, '.baori'))
  writeFileSync(join(root, frozenPath), frozen)
  return root
}

// @obligation AC-35
void test('the fingerprint of LF case text equals the fixture digest (AC-35)', () => {
  assert.equal(caseFingerprint(caseText), pinned.fingerprint)
})

// @obligation AC-35
void test('the normalised bytes are the UTF-8 bytes of LF text, unchanged (AC-35)', () => {
  assert.deepEqual(Buffer.from(normalisedBytes(caseText)), Buffer.from(caseText, 'utf8'))
})

// @obligation AC-35
void test('a CR line ending is refused with case-yaml-unsafe (AC-35)', () => {
  const message = refusedWith('case-yaml-unsafe', () =>
    caseFingerprint(caseText.replaceAll('\n', '\r\n')),
  )
  assert.match(message, /CR line ending\. Save it as one plain YAML document/)
})

// @obligation AC-35
void test('a lone CR is refused with case-yaml-unsafe (AC-35)', () => {
  refusedWith('case-yaml-unsafe', () => normalisedBytes('summary: one\rtwo\n'))
})

// @obligation AC-35
void test('a byte-order mark is refused with case-yaml-unsafe (AC-35)', () => {
  const message = refusedWith('case-yaml-unsafe', () =>
    caseFingerprint(String.fromCharCode(0xfeff) + caseText),
  )
  assert.match(message, /byte-order mark/)
})

// @obligation AC-35
void test('text that is not valid UTF-8 is refused with case-yaml-unsafe (AC-35)', () => {
  refusedWith('case-yaml-unsafe', () => normalisedBytes('summary: \uD800\n'))
})

// @obligation AC-35
void test('a case id names its real case, made-up copy and frozen test (AC-35)', () => {
  assert.deepEqual(casePathsOf(caseId), {
    real: `.baori/cases/${caseId}.yaml`,
    madeUp: `tests/cases/${caseId}.made-up.yaml`,
    caseTest: `tests/cases/${caseId}.case-test.json`,
  })
})

// @obligation AC-35
void test('an id that could leave the cases folder is refused with case-not-found (AC-35)', () => {
  refusedWith('case-not-found', () => casePathsOf('../C-01M89HTRXP29V1Q0SWGP814FR5'))
})

// @obligation AC-35
void test('no freeze record means no case is frozen (AC-35)', async () => {
  assert.deepEqual(await readFrozen(projectWith()), { cases: {} })
})

// @obligation AC-35
void test('the freeze record gives each frozen case its fingerprint and test digest (AC-35)', async () => {
  const cases = {
    [caseId]: { fingerprint: digest('a'), case_test: digest('b'), made_up: digest('c') },
  }
  assert.deepEqual(await readFrozen(projectWith(JSON.stringify({ cases }))), { cases })
})

// @obligation AC-35
void test('a freeze record that is not JSON is refused with case-frozen (AC-35)', async () => {
  const message = await frozenRefusal(projectWith('{'))
  assert.match(message, /^\.baori\/frozen\.json cannot be read: it is not JSON\. Restore it/)
})

// @obligation AC-35
void test('a freeze record with another shape is refused with case-frozen (AC-35)', async () => {
  for (const body of [[], { cases: {}, more: 1 }, { cases: [] }]) {
    const message = await frozenRefusal(projectWith(JSON.stringify(body)))
    assert.match(message, /it is not an object holding only cases/)
  }
})

// @obligation AC-35
void test('a freeze entry with a bad id or digest is refused with case-frozen (AC-35)', async () => {
  const entries = [
    { 'C-bad': { fingerprint: digest('a'), case_test: digest('b'), made_up: digest('c') } },
    { [caseId]: { fingerprint: 'sha256:short', case_test: digest('b'), made_up: digest('c') } },
    { [caseId]: { fingerprint: digest('a'), case_test: 7, made_up: digest('c') } },
    {
      [caseId]: { fingerprint: digest('a'), case_test: digest('b'), made_up: digest('c'), more: 1 },
    },
    { [caseId]: 'frozen' },
  ]
  for (const cases of entries) {
    const message = await frozenRefusal(projectWith(JSON.stringify({ cases })))
    assert.match(message, /a case entry is not a case id/)
  }
})

// @obligation AC-35
void test('a freeze record that cannot be read is refused with case-frozen (AC-35)', async () => {
  const root = projectWith()
  mkdirSync(join(root, frozenPath), { recursive: true })
  const message = await frozenRefusal(root)
  assert.match(message, /reading it failed with EISDIR/)
  assert.doesNotMatch(message, new RegExp(root))
})

// @obligation AC-35
void test('the scan kinds are exactly the scrub kinds of case.json (AC-35)', () => {
  const schema = createRequire(import.meta.url)('@baori/contract/schema/case.json') as {
    properties: {
      scrub: { properties: { replaced: { items: { properties: { kind: { enum: string[] } } } } } }
    }
  }
  const kinds = schema.properties.scrub.properties.replaced.items.properties.kind.enum
  assert.deepEqual([...scanKinds], kinds)
})

// @obligation AC-35
void test('case-test.json names what the code records: the case digest of case.json, sha256 of the whole normalised file (AC-35)', async () => {
  const { contractSchemas } = await import('@baori/contract')
  assert.match(
    String(contractSchemas.case.description),
    /The case digest is sha256 of the file's normalised bytes/u,
  )
  const caseTest = createRequire(import.meta.url)('@baori/contract/schema/case-test.json') as {
    properties: { fingerprint: { description: string } }
  }
  assert.match(
    caseTest.properties.fingerprint.description,
    /^The case digest of case\.json: sha256 of the whole normalised bytes/u,
  )
  const text = 'agent: refund\nsummary: one\n'
  const { createHash } = await import('node:crypto')
  assert.equal(caseFingerprint(text), `sha256:${createHash('sha256').update(text).digest('hex')}`)
  assert.notEqual(caseFingerprint(text), caseFingerprint(text.replace('one', 'two')))
})
