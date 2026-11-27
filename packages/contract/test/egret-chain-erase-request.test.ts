import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkEraseRequest, readEraseRequest } from '../src/index.js'
import { payloadTypes } from '../src/signing/index.js'

type Json = Record<string, unknown>
const request = JSON.parse(
  readFileSync(new URL('../conformance/erase-request/pass/request.json', import.meta.url), 'utf8'),
) as Json

// @obligation AC-68
void test('AC-68: an erase request with fingerprint, environment, policy digest, issued_at and nonce passes', () => {
  assert.deepEqual(Object.keys(request).sort(), [
    'application',
    'case_fingerprint',
    'doc_type',
    'environment',
    'issued_at',
    'nonce',
    'policy_digest',
    'schema_version',
  ])
  assert.ok(checkEraseRequest(request).ok)
  assert.ok(readEraseRequest(request).ok)
  assert.ok(payloadTypes.includes('application/vnd.baori.erase-request.v1+json'))
})

// @obligation AC-68
void test('AC-68: an erase request carrying case content fails', () => {
  assert.equal(checkEraseRequest({ ...request, case: 'The made-up refund case.' }).ok, false)
})

// @obligation AC-68
void test('AC-68: an erase request with no policy digest fails', () => {
  const withoutPolicy = Object.fromEntries(
    Object.entries(request).filter(([key]) => key !== 'policy_digest'),
  )
  assert.equal(checkEraseRequest(withoutPolicy).ok, false)
  assert.equal(readEraseRequest(withoutPolicy).ok, false)
})

const subjectRequest = JSON.parse(
  readFileSync(new URL('../conformance/erase-request/pass/subject.json', import.meta.url), 'utf8'),
) as Json

// @obligation AC-70
void test('AC-70: a subject erase request names the subject by kind and id and carries no case fingerprint', () => {
  assert.equal(subjectRequest.scope, 'subject')
  assert.ok(checkEraseRequest(subjectRequest).ok)
  assert.ok(readEraseRequest(subjectRequest).ok)
  assert.equal(
    checkEraseRequest({ ...subjectRequest, case_fingerprint: request.case_fingerprint }).ok,
    false,
  )
  assert.equal(checkEraseRequest({ ...request, subject: subjectRequest.subject }).ok, false)
  const withoutSubject = Object.fromEntries(
    Object.entries(subjectRequest).filter(([key]) => key !== 'subject'),
  )
  assert.equal(checkEraseRequest(withoutSubject).ok, false)
  assert.equal(readEraseRequest(withoutSubject).ok, false)
})
