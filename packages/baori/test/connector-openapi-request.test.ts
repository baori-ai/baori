import assert from 'node:assert/strict'
import { test } from 'node:test'

import { openapiTools } from '../src/connectors/openapi/operations.js'
import type { ApiSpec } from '../src/connectors/openapi/read-spec.js'
import { requestOf } from '../src/connectors/openapi/request-map.js'
import { serverOf, serverRefusal } from '../src/connectors/openapi/servers.js'

const json = (schema: object): object => ({ content: { 'application/json': { schema } } })
const object = { type: 'object', properties: { subject: { type: 'string' } } }
const specWith = (servers: unknown): ApiSpec => ({
  connection: 'desk',
  file: 'specs/desk.json',
  document: {
    servers,
    paths: { '/tickets': { post: { operationId: 'createTicket', requestBody: json(object) } } },
  },
  whole: (value) => value,
})

void test('FR-1: path and query parameters are placed by name and a flat JSON body is sent as JSON', () => {
  const parameters = [
    { name: 'id', in: 'path' },
    { name: 'expand', in: 'query' },
  ]
  assert.deepEqual(requestOf(undefined, { parameters, requestBody: json(object) }), {
    body: 'flat',
    encoding: 'json',
    in: { id: 'path', expand: 'query' },
  })
})

void test('FR-1: a body that is no object or clashes with a parameter is held whole', () => {
  const parameters = [{ name: 'subject', in: 'query' }]
  assert.deepEqual(requestOf(parameters, { requestBody: json(object) }), {
    body: 'whole',
    encoding: 'json',
    in: { subject: 'query' },
  })
  assert.deepEqual(requestOf(undefined, { requestBody: json({ type: 'array' }) }), {
    body: 'whole',
    encoding: 'json',
  })
})

void test('FR-1: a form body is sent form encoded and an operation with no body sends none', () => {
  const form = { content: { 'application/x-www-form-urlencoded': { schema: object } } }
  assert.deepEqual(requestOf(undefined, { requestBody: form }), { body: 'flat', encoding: 'form' })
  assert.deepEqual(requestOf(undefined, {}), { body: 'none' })
})

void test('FR-39: a header or cookie parameter gives the one reason the tool is not called live', () => {
  for (const place of ['header', 'cookie']) {
    const made = requestOf([{ name: 'X-Trace', in: place }], {})
    assert.deepEqual(made, {
      refused: `its parameter X-Trace is a ${place}, which the guard does not send live`,
    })
  }
})

void test('FR-39: a multipart body gives the one reason the tool is not called live', () => {
  const body = { content: { 'multipart/form-data': { schema: object } } }
  assert.deepEqual(requestOf(undefined, { requestBody: body }), {
    refused: 'its body is multipart/form-data, which the guard does not send live',
  })
})

void test('FR-1: the server is the first usable https address with no trailing slash', () => {
  const spec = specWith([{ url: 'http://desk.example' }, { url: 'https://API.desk.example/v1/' }])
  assert.equal(serverOf(spec), 'https://api.desk.example/v1')
  assert.equal(serverRefusal(spec), undefined)
  const [entry] = openapiTools(spec, {})
  assert.deepEqual(entry?.[1].request, { body: 'flat', encoding: 'json' })
})

void test('FR-1: a server with a variable refuses every tool of the description live', () => {
  const spec = specWith([{ url: 'https://{tenant}.desk.example' }])
  const refused =
    'its description names its server with a variable, which the guard does not fill live'
  assert.equal(serverOf(spec), undefined)
  const [entry] = openapiTools(spec, {})
  assert.deepEqual(entry?.[1].request, { refused })
  assert.equal(
    serverRefusal(specWith([])),
    'its description names no https server for the guard to call',
  )
})

void test('AC-41: the request block stays outside the hash, so a tool hashes as before', () => {
  const plain = openapiTools(specWith([{ url: 'https://desk.example' }]), {})
  const varied = openapiTools(specWith([{ url: 'https://{t}.desk.example' }]), {})
  assert.equal(plain[0]?.[1].hash, varied[0]?.[1].hash)
  assert.notDeepEqual(plain[0]?.[1].request, varied[0]?.[1].request)
})
