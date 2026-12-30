import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Connections } from '@baori/contract'

import type { CliSeams } from '../src/cli/main.js'
import { logsCommand } from '../src/cli/logs/logs-command.js'
import { pullCommand } from '../src/cli/pull/pull-command.js'
import { rollbackCommand } from '../src/cli/rollback/rollback-command.js'
import { keep } from './cli-support.js'
import {
  keptReleases,
  recordOf,
  recordVersion,
  safeName,
} from '../src/cli/deploy/release/release-record.js'
import { digestOf, folder, releaseOf } from './ship/release-support.js'

import { compileApprovers, type ApproverSources } from '../src/approvers/compile-approvers.js'
import type { ApproverSpecs } from '../src/approvers/define-approvers.js'
import type { ConnectorPackage } from '../src/connectors/package/registry.js'

// @obligation AC-20 AC-28

const guid = '0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d'

const connections = {
  format: 1,
  connections: {
    slack: { driver: 'slack' },
    teams: { driver: 'teams' },
    desk: { driver: 'deskchat' },
    bare: { driver: 'plain' },
  },
} as unknown as Connections

const packages = [
  { block: { driver: 'slack', approvals: { channel: 'slack' } } },
  { block: { driver: 'teams', approvals: { channel: 'teams' } } },
  { block: { driver: 'deskchat', approvals: { channel: 'deskchat' } } },
  { block: { driver: 'plain' } },
] as unknown as readonly ConnectorPackage[]

const sources: ApproverSources = { connections, packages }
const compile = (specs: unknown) => compileApprovers(specs as ApproverSpecs, sources)
const refusal = (error: Error, ...parts: RegExp[]): boolean => {
  for (const part of parts) assert.match(error.message, part)
  return true
}

void test('AC-28: an identity that is not kebab-case is refused with the fix', () => {
  assert.throws(
    () => compile({ 'Sara Lead': { slack: 'U1' } }),
    (e: Error) =>
      refusal(
        e,
        /Sara Lead/u,
        /is not an identity name\. Name it in kebab-case, like support-lead/u,
      ),
  )
})

void test('AC-28: a channel the connections do not declare is refused naming the connection', () => {
  assert.throws(
    () => compile({ sara: { nowhere: 'U1' } }),
    (e: Error) =>
      refusal(e, /names the channel nowhere, which config\/connections\.ts does not declare/u),
  )
})

void test('AC-28: a channel whose driver declares no approval channel is refused naming the driver', () => {
  assert.throws(
    () => compile({ sara: { bare: 'x1' } }),
    (e: Error) =>
      refusal(e, /names the channel bare, whose driver plain declares no approval channel/u),
  )
})

void test('AC-28: a Slack id that is a display name is refused with the profile hint, and a Teams one with the Entra hint', () => {
  assert.throws(
    () => compile({ sara: { slack: 'sara@acme.test' } }),
    (e: Error) =>
      refusal(e, /not a slack user id/u, /Copy the member id from the person's profile/u),
  )
  assert.throws(
    () => compile({ sara: { teams: 'Sara' } }),
    (e: Error) =>
      refusal(
        e,
        /not a teams user id/u,
        /Copy the person's object id from Microsoft Entra, in lowercase/u,
      ),
  )
  assert.throws(
    () => compile({ sara: { slack: 42 } }),
    (e: Error) => refusal(e, /the value 42, which is not a slack user id/u),
  )
})

void test('AC-28: a channel with no id shape takes a kebab-case member id and refuses another', () => {
  assert.deepEqual(compile({ sara: { desk: 'sara-1' } }).people, {
    sara: { roles: [], channels: { desk: 'sara-1' } },
  })
  assert.throws(
    () => compile({ sara: { desk: 'Sara One' } }),
    (e: Error) => refusal(e, /not a deskchat user id/u),
  )
})

void test('AC-28: a Teams directory object id in lowercase is accepted', () => {
  assert.deepEqual(compile({ sara: { teams: guid } }).people.sara?.channels, { teams: guid })
})

void test('AC-28: an issuer subject is kept, issuers are sorted, and an empty users map adds no users', () => {
  const compiled = compile({
    sara: { slack: 'U1', users: { 'zeta-idp': 'sub-9', 'alpha-idp': 'sub-1' } },
    maya: { slack: 'U2', users: {} },
  })
  assert.deepEqual(Object.keys(compiled.people.sara?.users ?? {}), ['alpha-idp', 'zeta-idp'])
  assert.equal(compiled.people.maya?.users, undefined)
})

void test('AC-28: a subject that is an email, empty, too long or not text, or an issuer that is not a name, is refused', () => {
  const bad: readonly [string, unknown][] = [
    ['idp', 'sara@acme.test'],
    ['idp', ''],
    ['idp', 'x'.repeat(256)],
    ['idp', 7],
    ['Bad Issuer', 'sub-1'],
  ]
  for (const [issuer, subject] of bad)
    assert.throws(
      () => compile({ sara: { slack: 'U1', users: { [issuer]: subject } } }),
      (e: Error) =>
        refusal(
          e,
          /which is not a subject\. Copy the person's sub from the issuer, never an email/u,
        ),
    )
})

void test('AC-28: operator true marks the person, false marks no one, and another value is refused', () => {
  const compiled = compile({
    sara: { slack: 'U1', operator: true },
    maya: { slack: 'U2', operator: false },
  })
  assert.equal(compiled.people.sara?.operator, true)
  assert.equal(compiled.people.maya?.operator, undefined)
  assert.throws(
    () => compile({ sara: { slack: 'U1', operator: 'yes' } }),
    (e: Error) =>
      refusal(e, /gives operator a value that is not true or false\. Write operator: true/u),
  )
})

void test('AC-143: personalData true marks the person, apart from operator, and another value is refused', () => {
  const compiled = compile({
    sara: { slack: 'U1', personalData: true },
    maya: { slack: 'U2', operator: true, personalData: false },
  })
  assert.equal(compiled.people.sara?.personalData, true)
  assert.equal(compiled.people.sara.operator, undefined)
  assert.equal(compiled.people.maya?.personalData, undefined)
  assert.throws(
    () => compile({ sara: { slack: 'U1', personalData: 'yes' } }),
    (e: Error) =>
      refusal(
        e,
        /gives personalData a value that is not true or false\. Write personalData: true/u,
      ),
  )
})

void test('AC-28: people and channels are sorted by name, and roles are copied', () => {
  const compiled = compile({
    zoe: { roles: ['lead'], teams: guid, slack: 'U3' },
    amy: { slack: 'U1' },
    bob: { slack: 'U2' },
  })
  assert.deepEqual(Object.keys(compiled.people), ['amy', 'bob', 'zoe'])
  assert.deepEqual(Object.keys(compiled.people.zoe?.channels ?? {}), ['slack', 'teams'])
  assert.deepEqual(compiled.people.zoe?.roles, ['lead'])
})

void test('AC-28: the same user id on the same channel for two people is refused naming the first', () => {
  assert.throws(
    () => compile({ amy: { slack: 'U1' }, bob: { slack: 'U1' } }),
    (e: Error) => refusal(e, /bob/u, /gives slack the user id U1, which amy has too/u),
  )
})

void test('AC-28: the same id on two different channels is not a duplicate', () => {
  assert.doesNotThrow(() => compile({ amy: { slack: 'U1' }, bob: { desk: 'u1' } }))
})

void test('AC-28: rollback and pull with no connected server say how to connect, whatever network seams they are given', async () => {
  const f = folder()
  try {
    const none = {} as CliSeams
    const given = {
      fetch: (() => Promise.reject(new Error('no network'))) as typeof fetch,
      road: {},
    } as unknown as CliSeams
    for (const seams of [none, given]) {
      await assert.rejects(
        rollbackCommand([], keep(f.root), seams),
        /not connected to a server\. Run baori policy:send --to <server address> first\./u,
      )
      await assert.rejects(
        logsCommand(['--env', 'production'], keep(f.root), seams),
        /not connected to a server/u,
      )
      await assert.rejects(
        pullCommand([`sha256:${'1'.repeat(64)}`], keep(f.root), seams),
        /not connected to a server\. Run baori policy:send --to <server address> first\./u,
      )
    }
  } finally {
    f.drop()
  }
})

const recordText = (
  change: Record<string, unknown> = {},
  release: Record<string, unknown> = {},
): string =>
  JSON.stringify({
    version: recordVersion,
    target: 'aws',
    environment: 'production',
    live: digestOf(0),
    rollbackTo: null,
    releases: [{ ...releaseOf(0), ...release }],
    ...change,
  })

void test('AC-28: a kept-releases file that is read back keeps its release, its migration and its rollback digest', () => {
  const record = recordOf(
    recordText({ rollbackTo: digestOf(1) }, { migration: { level: 5, breaking: true } }),
  )
  assert.equal(record.rollbackTo, digestOf(1))
  assert.deepEqual(record.releases[0]?.migration, { level: 5, breaking: true })
  assert.equal(recordOf(recordText()).releases[0]?.migration, undefined)
})

void test('AC-28: a kept-releases file that cannot be trusted is refused with the normal deploy as the fix', () => {
  const bad: readonly [string, RegExp][] = [
    ['{not json', /is not JSON/u],
    [recordText({ version: 9 }), /is version 9, not 1/u],
    [recordText({ live: '' }), /lacks its target, environment, live digest or releases/u],
    [recordText({ releases: 'none' }), /lacks its target/u],
    [
      recordText({ releases: Array.from({ length: keptReleases + 1 }, () => releaseOf(0)) }),
      /too many releases/u,
    ],
    [recordText({}, { digest: digestOf(3) }), /does not name its image and runtime by digest/u],
    [recordText({}, { image: 7 }), /does not name its image and runtime by digest/u],
    [recordText({}, { runtimeDigest: 'latest' }), /does not name its image and runtime by digest/u],
    [recordText({}, { signature: '' }), /lacks its signed payload, signature or key/u],
    [recordText({}, { payload: 'bm90IGpzb24=' }), /does not bind the runtime digest/u],
    [
      recordText({}, { payload: Buffer.from('{"optional":null}').toString('base64') }),
      /does not bind the runtime digest/u,
    ],
    [
      recordText(
        {},
        { payload: Buffer.from('{"optional":{"baori.runtime-digest":4}}').toString('base64') },
      ),
      /does not bind the runtime digest/u,
    ],
    [recordText({}, { pinBundle: undefined }), /no readable runtime pin bundle/u],
    [
      recordText({}, { pinBundle: { image: 'x', payload: 'a', signature: 'b' } }),
      /no readable runtime pin bundle/u,
    ],
    [
      recordText({}, { pinBundle: { ...releaseOf(0).pinBundle, signature: '' } }),
      /no readable runtime pin bundle/u,
    ],
    [
      recordText({}, { migration: { level: 1.5, breaking: false } }),
      /schema level that is not readable/u,
    ],
    [
      recordText({}, { migration: { level: 1, breaking: 'no' } }),
      /schema level that is not readable/u,
    ],
    [recordText({}, { migration: null }), /schema level that is not readable/u],
  ]
  for (const [text, said] of bad) assert.throws(() => recordOf(text), said)
  assert.throws(() => recordOf('null'), /./u)
})

void test('AC-28: a target name is safe in a file name only when it starts with a letter or digit and holds no path', () => {
  assert.equal(safeName('aws-production_1'), true)
  assert.equal(safeName('../escape'), false)
  assert.equal(safeName('-lead'), false)
})
