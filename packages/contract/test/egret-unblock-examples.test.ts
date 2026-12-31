// @obligation AC-02
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkLocationRequest, checkViewLink } from '../src/index.js'
import { defChecker } from '../src/pinning/fixtures.js'

type Json = Record<string, unknown>
const text = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const read = (path: string): Json => JSON.parse(text(path)) as Json

const routeRefusals = (name: string): string[] => {
  const paths = read(`schema/${name}.json`).paths as Record<string, Record<string, Json>>
  const codes = Object.values(paths).flatMap((path) =>
    Object.values(path).flatMap((operation) =>
      Object.values(operation.responses as Record<string, Json>).flatMap(
        (response) => (response['x-baori-refusals'] as string[] | undefined) ?? [],
      ),
    ),
  )
  return [...new Set(codes)]
}

// @obligation AC-47
void test('AC-47: the wording of a kept resource shows a secrets path of one environment and never one name for all', () => {
  const said = [
    ...text('schema/location-upload.json').matchAll(/such as (baori\/\S+) for a secrets path/gu),
  ]
  assert.deepEqual(
    said.map((one) => one[1]),
    ['baori/baori-acme-staging-1f2e3d4c'],
  )
  assert.doesNotMatch(text('schema/location-upload.json'), /baori\/<name>/u)
})

// @obligation AC-02
void test('AC-02: the config, location and view-link examples pass their schemas and show every enum value', () => {
  for (const name of ['config-upload', 'location-upload'] as const) {
    const refusal = defChecker(name, 'Refusal', 'writer')
    const examples = JSON.parse(text(`examples/${name}/refusals.json`)) as {
      status: number
      body: Json
    }[]
    for (const { body } of examples) assert.ok(refusal(body), `${name} ${String(body.code)}`)
    assert.deepEqual(
      examples.map(({ body }) => body.code),
      routeRefusals(name),
      name,
    )
  }
  const configAnswer = defChecker('config-upload', 'ConfigAnswer', 'writer')
  const configAnswers = JSON.parse(text('examples/config-upload/answers.json')) as Json[]
  for (const answer of configAnswers) assert.ok(configAnswer(answer), String(answer.state))
  assert.deepEqual(
    configAnswers.map((answer) => answer.state),
    ['applied', 'already-applied'],
  )
  const locationAnswer = defChecker('location-upload', 'LocationAnswer', 'writer')
  const locationAnswers = JSON.parse(text('examples/location-upload/answers.json')) as {
    resources: { kind: string }[]
  }[]
  for (const answer of locationAnswers) assert.ok(locationAnswer(answer))
  const resource = (
    (read('schema/location-upload.json').components as Json).schemas as Record<string, Json>
  ).Resource as { properties: { kind: { enum: string[] } } }
  assert.deepEqual(
    locationAnswers.flatMap((answer) => answer.resources.map(({ kind }) => kind)).sort(),
    [...resource.properties.kind.enum].sort(),
  )
  const retention = read('examples/location-request/retention.json')
  assert.ok(checkLocationRequest(retention).ok)
  const environment = (read('schema/location-request.json').$defs as Record<string, Json>)
    .locationEnvironment as { properties: { log_retention_days: { enum: number[] } } }
  assert.deepEqual(
    (retention.environments as Json[]).map((one) => one.log_retention_days),
    environment.properties.log_retention_days.enum,
  )
  for (const purpose of ['names', 'compare', 'samples']) {
    const link = read(`examples/view-link/${purpose}.json`)
    assert.ok(checkViewLink(link).ok, purpose)
    assert.equal(link.purpose, purpose)
  }
})
