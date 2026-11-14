import type { CatalogCode } from '../../src/index.js'
import { runConfig } from '../../src/compile/config/run-config.js'
import type { McpResult } from '../../src/connectors/mcp/guard-mcp.js'
import { recordCall, type Named } from '../../src/connectors/record/record.js'
import { readAnswers } from '../../src/connectors/recorded.js'
import { compiledTools } from '../../src/connectors/tools-file.js'
import { unrecorded } from '../../src/errors/connectors/fakes.js'
import {
  fakeMissing,
  fakeSignIn,
  makeBadName,
  makeFolderTaken,
  farSideFailed,
  packageOperationUnknown,
  packageReadWrites,
} from '../../src/errors/connectors/packages.js'
import { connectorPackages } from '../../src/connectors/package/registry.js'
import { within } from '../config-support.js'
import { installedFiles } from './package-support.js'
import { recording } from './record-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const search = { connection: 'tracker', tool: 'search-issues', input: '{"query":"x"}' }
const create = { connection: 'tracker', tool: 'create-issue', input: '{"title":"x"}' }

const recorded =
  (named: Named, result: McpResult = {}, pinned = true) =>
  async (): Promise<unknown> => {
    const project = await recording(pinned)
    try {
      const { connections } = await runConfig(project.root)
      const say = (): void => undefined
      const call = (): Promise<McpResult> => Promise.resolve(result)
      const run = { root: project.root, connections, environment: {}, say, call }
      return await recordCall(run, named)
    } finally {
      project.drop()
    }
  }

const later = (run: () => unknown) => () => Promise.resolve().then(run)

export const recordCases: readonly Case[] = [
  [
    'connector-unrecorded',
    'an MCP call on fakes with no recorded answer',
    later(() => {
      throw unrecorded('tracker', 'search-issues')
    }),
  ],
  [
    'connector-tools-unreadable',
    'a compiled tools file that is not one',
    (): Promise<unknown> =>
      within({ '.baori/tools.json': '{ "format": 9 }' }, (root) =>
        Promise.resolve().then(() => compiledTools(root)),
      ),
  ],
  [
    'connector-answers-unreadable',
    'a recorded answers file that is not one',
    (): Promise<unknown> =>
      within({ '.baori/pinned/tracker.answers.json': '{ "format": 9 }' }, (root) =>
        Promise.resolve().then(() => readAnswers(root, 'tracker')),
      ),
  ],
  ['connector-record-no-pin', 'a recording with no pinned list', recorded(search, {}, false)],
  [
    'connector-record-unknown-tool',
    'a recording of a tool the pin does not hold',
    recorded({ ...search, tool: 'close-issue' }),
  ],
  [
    'connector-record-bad-input',
    'a recording whose input is not a JSON object',
    recorded({ ...search, input: '[]' }),
  ],
  ['connector-record-no-terminal', 'a recording of a write with no terminal', recorded(create)],
  [
    'connector-record-failed',
    'a recording the server answers with an error',
    recorded(search, { isError: true, content: [{ type: 'text', text: 'Bearer fake-key' }] }),
  ],
  [
    'connector-record-answer-shape',
    'a recording whose answer does not fit the pinned output',
    recorded(search, { structuredContent: { issues: 7 } }),
  ],
]

export const packageCases: readonly Case[] = [
  [
    'connector-package-bad',
    'a connector package whose baori block is not one',
    (): Promise<unknown> =>
      within(installedFiles({ '@baori/connector-payments': { kind: 'connector' } }), (root) =>
        Promise.resolve().then(() => connectorPackages(root)),
      ),
  ],
  [
    'connector-package-operation',
    'a package tool that names an operation its description does not hold',
    later(() => {
      throw packageOperationUnknown({ name: 'p', tool: 'refund', operation: 'gone', known: [] })
    }),
  ],
  [
    'connector-package-read',
    'a package tool declared read on an operation that writes',
    later(() => {
      throw packageReadWrites('@baori/connector-payments', 'refund', 'POST')
    }),
  ],
  [
    'connector-fake-missing',
    'a package tool its fake does not answer',
    later(() => {
      throw fakeMissing('@baori/connector-payments', 'refund')
    }),
  ],
  [
    'connector-fake-sign-in',
    'a per-person fake asked by a run with no signed-in person',
    later(() => {
      throw fakeSignIn('calendar')
    }),
  ],
  [
    'connector-make-bad-name',
    'a connector name that cannot name a package',
    later(() => {
      throw makeBadName('name', 'Help Desk')
    }),
  ],
  [
    'connector-make-exists',
    'a connector folder that is already there',
    later(() => {
      throw makeFolderTaken('connector-help-desk')
    }),
  ],
  [
    'connector-far-side-failed',
    'an answer on fakes that the far side reports as a failure',
    later(() => {
      throw farSideFailed('chat/post-message', 'channel_not_found')
    }),
  ],
]
