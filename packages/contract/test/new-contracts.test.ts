import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readdirSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  checkBaoriState,
  checkCaseFile,
  checkReceipt,
  checkRelease,
  checkSourceUpload,
  checkTrustPolicy,
  conformanceFixtures,
  contractNames,
  fixtureVerdict,
  readBaoriState,
  readCaseFile,
  readReceipt,
  readRelease,
  readSourceUpload,
  readTrustPolicy,
  readerSchemas,
  contractSchemaIds,
  contractSchemas,
  type Fixture,
} from '../src/index.js'
import { commonChecker } from '../src/pinning/fixtures.js'
import { newAjv } from '../src/validate.js'

const fixtures = conformanceFixtures()
const valueOf = (contract: string, kind: 'pass' | 'fail', name: string): unknown => {
  const found: Fixture | undefined = fixtures.find(
    (f) => f.contract === contract && f.kind === kind && f.name === name,
  )
  assert.ok(found, `no fixture ${contract}/${kind}/${name}`)
  return found.value
}

// @obligation AC-7
void test('AC-7: the seven schemas validate their research examples', () => {
  for (const wanted of [contractSchemas, readerSchemas]) {
    const ajv = newAjv()
    ajv.addSchema(wanted.common)
    for (const name of ['release', 'trustPolicy', 'state', 'case', 'receipt'] as const) {
      assert.doesNotThrow(() => ajv.compile(wanted[name]), `${name} compiles strictly`)
    }
  }
  for (const [contract, name] of [
    ['release', 'image-target'],
    ['release', 'source-target'],
    ['trust-policy', 'example'],
    ['state', 'example'],
    ['case', 'example'],
    ['receipt', 'example'],
    ['source-upload', 'request'],
  ] as const) {
    const value = valueOf(contract, 'pass', name)
    assert.equal(fixtureVerdict(contract, value, 'writer'), true, `${contract} ${name} writer`)
    assert.equal(fixtureVerdict(contract, value, 'reader'), true, `${contract} ${name} reader`)
  }
  assert.ok(checkRelease(valueOf('release', 'pass', 'image-target')).ok)
  assert.ok(checkTrustPolicy(valueOf('trust-policy', 'pass', 'example')).ok)
  assert.ok(checkBaoriState(valueOf('state', 'pass', 'example')).ok)
  assert.ok(checkCaseFile(valueOf('case', 'pass', 'example')).ok)
  assert.ok(checkReceipt(valueOf('receipt', 'pass', 'example')).ok)
  assert.ok(checkSourceUpload(valueOf('source-upload', 'pass', 'request')).ok)
})

// @obligation AC-7
void test('AC-7: every schema carries its v1 id and contract version 1.0.0, release at its additive 1.1.0', () => {
  const ids = [
    ['release', contractSchemas.release],
    ['trust-policy', contractSchemas.trustPolicy],
    ['state', contractSchemas.state],
    ['case', contractSchemas.case],
    ['receipt', contractSchemas.receipt],
    ['source-upload', contractSchemas.sourceUpload],
  ] as const
  for (const [name, schema] of ids) {
    assert.equal(schema.$id, `https://baori.ai/schema/${name}/v1.json`, name)
    assert.equal(schema['x-baori-contract-version'], name === 'release' ? '1.1.0' : '1.0.0', name)
  }
  assert.equal(contractSchemaIds.sourceUpload, contractSchemas.sourceUpload.$id)
  assert.equal(contractSchemaIds.trustPolicy, contractSchemas.trustPolicy.$id)
})

// @obligation AC-9
void test('AC-9: fixtures agree in both languages', () => {
  const root = fileURLToPath(new URL('../conformance', import.meta.url))
  for (const contract of contractNames) {
    for (const kind of ['pass', 'fail'] as const) {
      const files = readdirSync(join(root, contract, kind))
      const documents = files.filter((f) => !f.endsWith('.expect.json'))
      const expects = files.filter((f) => f.endsWith('.expect.json'))
      assert.ok(documents.length > 0, `${contract}/${kind} has no fixture`)
      assert.equal(expects.length, documents.length, `${contract}/${kind} expect files`)
    }
  }
  for (const fixture of fixtures) {
    const label = `${fixture.contract}/${fixture.kind}/${fixture.name}`
    const { writer, reader } = fixture.expect
    const wrote = fixtureVerdict(fixture.contract, fixture.value, 'writer')
    const read = fixtureVerdict(fixture.contract, fixture.value, 'reader')
    assert.equal(wrote, writer, `${label} writer`)
    assert.equal(read, reader, `${label} reader`)
    if (fixture.kind === 'pass') assert.ok(writer && reader, `${label} passes in both modes`)
    else assert.equal(writer, false, `${label} is refused by the writer`)
    assert.equal(fixture.expect.rule === null, writer && reader, `${label} names its rule`)
  }
})

// @obligation AC-9
void test('AC-9: the check functions give the same verdicts as the fixtures', () => {
  const pairs = [
    ['release', checkRelease, readRelease],
    ['trust-policy', checkTrustPolicy, readTrustPolicy],
    ['state', checkBaoriState, readBaoriState],
    ['case', checkCaseFile, readCaseFile],
    ['receipt', checkReceipt, readReceipt],
    ['source-upload', checkSourceUpload, readSourceUpload],
  ] as const
  for (const [contract, write, read] of pairs) {
    for (const fixture of fixtures.filter((f) => f.contract === contract)) {
      assert.equal(write(fixture.value).ok, fixture.expect.writer, `${contract} ${fixture.name}`)
      assert.equal(read(fixture.value).ok, fixture.expect.reader, `${contract} ${fixture.name}`)
    }
  }
  const refused = checkRelease({})
  assert.ok(!refused.ok && refused.problems.length > 0)
})

// @obligation AC-9
void test('AC-9: a common fixture names a definition that exists', () => {
  assert.throws(() => commonChecker('noSuchDefinition', 'writer'), /no definition named/)
  assert.equal(commonChecker('digest', 'writer')('sha256:' + 'a'.repeat(64)), true)
})

type Json = null | boolean | number | string | Json[] | { [key: string]: Json }

const fingerprintFields = ['id', 'agent', 'input', 'amounts', 'expected'] as const

/** The case fingerprint rule of schema/case.json: the listed fields, sorted keys, no whitespace, sha256. */
const canonical = (value: Json): string => {
  if (Array.isArray(value)) return `[${value.map(canonical).join(',')}]`
  if (typeof value === 'object' && value !== null) {
    const keys = Object.keys(value).sort()
    return `{${keys.map((k) => `${JSON.stringify(k)}:${canonical(value[k] as Json)}`).join(',')}}`
  }
  return JSON.stringify(value)
}
const fingerprint = (file: Record<string, Json>): string => {
  const picked: Record<string, Json> = {}
  for (const field of fingerprintFields) if (file[field] !== undefined) picked[field] = file[field]
  return `sha256:${createHash('sha256').update(canonical(picked), 'utf8').digest('hex')}`
}

// @obligation AC-14
void test('AC-14: the case fingerprint rule', () => {
  const base = valueOf('case', 'pass', 'example') as Record<string, Json>
  const edited = valueOf('case', 'pass', 'edited-fields-outside-the-fingerprint') as Record<
    string,
    Json
  >
  assert.notEqual(edited.summary, base.summary)
  assert.equal(fingerprint(edited), fingerprint(base), 'fields outside the fingerprint')
  const input = { ...(base.input as Record<string, Json>), body: 'The vase is cracked.' }
  assert.notEqual(fingerprint({ ...base, input }), fingerprint(base), 'a field inside it')
  const backwards = Object.fromEntries(Object.entries(base.input as object).reverse()) as Json
  assert.equal(fingerprint({ ...base, input: backwards }), fingerprint(base), 'key order')
  assert.match(fingerprint(base), /^sha256:[0-9a-f]{64}$/)

  const rule = String(contractSchemas.case.description)
  for (const field of fingerprintFields) assert.ok(rule.includes(field), `names ${field}`)
  for (const words of [
    'Case fingerprint rule',
    'RFC 8785',
    'UTF-8',
    'sorted by UTF-16 code unit',
    'no byte-order mark',
    'case-fingerprint: <case id> <fingerprint>',
    'says nothing of its content',
    'outside the fingerprint',
  ]) {
    assert.ok(rule.includes(words), `the rule says "${words}"`)
  }
})

interface UploadOperation {
  operationId: string
  parameters: { name: string; in: string; required: boolean; schema: { $ref: string } }[]
  requestBody: { required: boolean; 'x-baori-max-body-bytes': number; content: object }
  responses: Record<string, { description: string; 'x-baori-refusals'?: string[] }>
}

interface UploadDocument {
  openapi: string
  jsonSchemaDialect: string
  paths: Record<string, Record<string, UploadOperation>>
  components: { schemas: Record<string, { $ref?: string }> }
}

const UPLOAD_PATH = '/_baori/v1/sources/{source_digest}'

/** The digest path parameter names a common digest, which takes sha256:<64 lowercase hex> and nothing else. */
const checkDigestParameter = (document: UploadDocument, put: UploadOperation): void => {
  const digest = put.parameters.find((p) => p.name === 'source_digest')
  assert.ok(digest !== undefined, 'the source_digest parameter')
  assert.deepEqual({ in: digest.in, required: digest.required }, { in: 'path', required: true })
  assert.equal(digest.schema.$ref, '#/components/schemas/SourceDigest')
  const digestRef = document.components.schemas.SourceDigest?.$ref ?? ''
  assert.equal(digestRef, 'https://baori.ai/schema/common/v1.json#/$defs/digest')
  const ajv = newAjv()
  ajv.addSchema(contractSchemas.common)
  const isDigest = ajv.compile({ $ref: digestRef })
  assert.equal(isDigest(`sha256:${'a'.repeat(64)}`), true)
  for (const bad of [`sha256:${'A'.repeat(64)}`, 'a'.repeat(64), 'sha256:abc', '../etc']) {
    assert.equal(isDigest(bad), false, bad)
  }
}

/** The body has a declared maximum size, and every refusal response names its refusal codes. */
const checkLimitAndRefusals = (put: UploadOperation): void => {
  assert.equal(put.requestBody.required, true)
  assert.equal(put.requestBody['x-baori-max-body-bytes'], 2 * 1024 ** 3)
  assert.deepEqual(Object.keys(put.requestBody.content), ['application/zstd'])
  assert.equal(put.responses['400']?.['x-baori-refusals']?.includes('digest-mismatch'), true)
  assert.deepEqual(put.responses['413']?.['x-baori-refusals'], ['body-too-large'])
  const named = Object.entries(put.responses).filter(([code]) => Number(code) >= 400)
  for (const [code, response] of named) {
    assert.ok((response['x-baori-refusals'] ?? []).length > 0, `${code} names its refusals`)
  }
}

// @obligation AC-17
void test('AC-17: the C11 source upload contract', () => {
  const document = contractSchemas.sourceUpload as unknown as UploadDocument
  assert.equal(document.openapi, '3.1.0')
  assert.equal(document.jsonSchemaDialect, 'https://json-schema.org/draft/2020-12/schema')
  assert.deepEqual(Object.keys(document.paths), [UPLOAD_PATH])
  const path = document.paths[UPLOAD_PATH] ?? {}
  assert.deepEqual(Object.keys(path), ['put'])
  const put = path.put
  assert.ok(put !== undefined, 'the PUT operation')
  checkDigestParameter(document, put)
  checkLimitAndRefusals(put)
})
