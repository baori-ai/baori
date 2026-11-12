import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkApprovers } from '@baori/contract'

import { compileApprovers } from '../src/approvers/compile-approvers.js'
import { defineApprovers, takeApprovers } from '../src/approvers/define-approvers.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { chatBlock, installedFiles } from './connectors/package-support.js'

const slackBlock = (): Record<string, unknown> =>
  (
    JSON.parse(
      readFileSync(join(import.meta.dirname, '../../connector-slack/package.json'), 'utf8'),
    ) as { baori: Record<string, unknown> }
  ).baori

const connections =
  "import { defineConnections, env } from 'BAORI'\n\nexport const c = defineConnections({\n" +
  "  slack: { driver: 'slack', key: env('SLACK_BOT_TOKEN') },\n" +
  "  chat: { driver: 'chat', key: env('CHAT_BOT_TOKEN') },\n})\n"

const approversFile = (body: string): string =>
  `import { defineApprovers } from 'BAORI'\n\nexport const a = defineApprovers(${body})\n`

const project = (body: string): Record<string, string> => ({
  ...installedFiles({
    '@baori/connector-slack': slackBlock(),
    '@acme/baori-connector-chat': chatBlock(),
  }),
  'config/connections.ts': connections,
  'config/approvers.ts': approversFile(body),
})

void test('AC-43: config/approvers.ts compiles to an approvers file keyed by Slack user id', () =>
  within(
    project("{ sara: { roles: ['support-lead'], slack: 'U01SUPPORT1' }, maya: { slack: 'W02X' } }"),
    async (root) => {
      const compiled = await runConfig(root)
      assert.deepEqual(compiled.compiledApprovers, {
        format: 1,
        people: {
          maya: { roles: [], channels: { slack: 'W02X' } },
          sara: { roles: ['support-lead'], channels: { slack: 'U01SUPPORT1' } },
        },
      })
      assert.equal(checkApprovers(compiled.compiledApprovers).ok, true)
    },
  ))

const refusedCases: readonly (readonly [string, string, RegExp])[] = [
  ['a display name', "{ sara: { slack: 'Sara Lee' } }", /not a slack user id/],
  ['an email', "{ sara: { slack: 'sara@acme.example' } }", /not a slack user id/],
  ['one id under two people', "{ sara: { slack: 'U01' }, maya: { slack: 'U01' } }", /maya has too/],
  ['a channel naming no connection', "{ sara: { teams: 'U01' } }", /does not declare/],
  ['a connection with no approval channel', "{ sara: { chat: 'U01' } }", /no approval channel/],
  ['an identity not in kebab-case', "{ Sara: { slack: 'U01' } }", /kebab-case/],
]

for (const [name, body, sentence] of refusedCases) {
  void test(`AC-37: the build refuses an approver entry with ${name}, naming it`, () =>
    within(project(body), async (root) => {
      const message = await refuses(runConfig(root), 'approver-bad-entry')
      assert.match(message, sentence)
      assert.match(message, /config\/approvers\.ts/)
    }))
}

void test('AC-37: defineApprovers outside config/approvers.ts is refused', () => {
  defineApprovers({ sara: { slack: 'U01' } })
  assert.throws(() => takeApprovers('config/models.ts'), /config\/approvers\.ts only/)
  assert.equal(takeApprovers('config/approvers.ts'), undefined)
})

void test('AC-41: an approver is never keyed by anything but the exact user id given', () => {
  const sources = {
    connections: {
      format: 1 as const,
      connections: { slack: { driver: 'slack', settings: {}, env: [] } },
    },
    packages: [{ name: '@baori/connector-slack', folder: '', block: slackBlock() as never }],
  }
  const compiled = compileApprovers(
    { sara: { roles: ['support-lead'], slack: 'U01SUPPORT1' } },
    sources,
  )
  assert.deepEqual(
    Object.values(compiled.people).map((one) => one.channels),
    [{ slack: 'U01SUPPORT1' }],
  )
})
