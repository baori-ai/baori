import type { CatalogCode } from '../../src/index.js'
import { readSpec } from '../../src/connectors/openapi/read-spec.js'
import { withSpecHosts } from '../../src/connectors/openapi/hosts.js'
import type { Choices } from '../../src/connectors/openapi/operations.js'
import { within } from '../config-support.js'
import { specOf, toolsOf } from './desk-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const spec = (body: object): string => JSON.stringify({ openapi: '3.1.0', ...body })

const reading =
  (files: Readonly<Record<string, string>>, file = 'specs/desk.json') =>
  (): Promise<unknown> =>
    within({ 'app/x.ts': '', ...files }, (root) =>
      Promise.resolve().then(() => {
        const read = readSpec(root, 'desk', file)
        return read.whole(read.document)
      }),
    )

const ref = (to: string): Readonly<Record<string, string>> => ({
  'specs/desk.json': spec({ a: { items: { $ref: to } } }),
})

export const specCases: readonly Case[] = [
  ['connector-spec-missing', 'an API description that is not in the project', reading({})],
  [
    'connector-spec-outside',
    'an API description named outside the project',
    reading({}, '../desk.json'),
  ],
  [
    'connector-spec-unreadable',
    'an API description that does not parse',
    reading({ 'specs/desk.json': '{' }),
  ],
  [
    'connector-spec-version',
    'an API description of another version',
    reading({ 'specs/desk.json': '{"swagger":"2.0"}' }),
  ],
  [
    'connector-ref-remote',
    'a reference to a web address',
    reading(ref('https://desk.example/a.json')),
  ],
  ['connector-ref-outside', 'a reference that leaves the project', reading(ref('../../a.json'))],
  ['connector-ref-missing', 'a reference to nothing', reading(ref('#/gone'))],
  ['connector-ref-loop', 'a reference that leads back to itself', reading(ref('#/a'))],
]

const answers = { responses: { '200': { description: 'ok' } } }

const tools =
  (paths: object, choices: Choices = {}) =>
  (): Promise<unknown> =>
    toolsOf(specOf(paths), choices)

const one = { '/a': { get: { operationId: 'getA', ...answers }, post: answers } }

export const operationCases: readonly Case[] = [
  [
    'connector-operation-clash',
    'two operations that would be one tool',
    tools({ ...one, '/b': { get: { operationId: 'get_a', ...answers } } }),
  ],
  [
    'connector-operation-no-name',
    'an operation that gives no usable tool name',
    tools({ '/a': { get: { operationId: '9', ...answers } } }),
  ],
  [
    'connector-operation-unknown',
    'an exclude that names no operation',
    tools(one, { exclude: ['gone'] }),
  ],
  [
    'connector-rename-clash',
    'a rename that lands on another tool',
    tools(one, { rename: { getA: 'post-a' } }),
  ],
  ['connector-rename-bad', 'a rename to no tool name', tools(one, { rename: { getA: 'Get A' } })],
]

export const hostCases: readonly Case[] = [
  [
    'connector-spec-no-hosts',
    'an API description with no usable server and no hosts line',
    (): Promise<unknown> =>
      within({ 'specs/desk.json': specOf({}) }, (root) =>
        Promise.resolve().then(() =>
          withSpecHosts(root, {
            format: 1,
            connections: {
              desk: { driver: 'openapi', settings: { spec: 'specs/desk.json' }, env: [] },
            },
          }),
        ),
      ),
  ],
]
