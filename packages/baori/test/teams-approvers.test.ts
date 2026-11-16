import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkApprovers } from '@baori/contract'

import { compileApprovers, type ApproverSources } from '../src/approvers/compile-approvers.js'
import { BuildError } from '../src/index.js'

const teamsBlock = (): Record<string, unknown> =>
  (
    JSON.parse(
      readFileSync(join(import.meta.dirname, '../../connector-teams/package.json'), 'utf8'),
    ) as { baori: Record<string, unknown> }
  ).baori

const sources: ApproverSources = {
  connections: {
    format: 1,
    connections: { teams: { driver: 'teams', settings: {}, env: [] } },
  },
  packages: [{ name: '@baori/connector-teams', folder: '', block: teamsBlock() as never }],
}

const sara = '0b1c2d3e-0000-4000-8000-00000000a001'

void test('AC-36: config/approvers.ts keys a person in Teams by their directory object id', () => {
  const compiled = compileApprovers({ sara: { roles: ['support-lead'], teams: sara } }, sources)
  assert.deepEqual(compiled.people.sara?.channels, { teams: sara })
  assert.equal(checkApprovers(compiled).ok, true)
})

const refused = (specs: Parameters<typeof compileApprovers>[0], sentence: RegExp): void => {
  assert.throws(
    () => compileApprovers(specs, sources),
    (error: unknown) =>
      error instanceof BuildError &&
      error.code === 'approver-bad-entry' &&
      sentence.test(error.message),
  )
}

void test('AC-36: a Teams id that is no lowercase directory object id is refused, saying where to copy it', () => {
  refused({ sara: { teams: 'Sara Lee' } }, /Copy the person's object id from Microsoft Entra/)
  refused({ sara: { teams: sara.toUpperCase() } }, /not a teams user id/)
  refused({ sara: { teams: '29:1presser' } }, /not a teams user id/)
})

void test('AC-36: the same Teams id under two people is refused, naming both', () => {
  refused({ sara: { teams: sara }, maya: { teams: sara } }, /which maya has too/)
})
