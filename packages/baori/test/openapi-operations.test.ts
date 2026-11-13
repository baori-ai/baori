import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkTools } from '@baori/contract'

import { jsonSchema } from '../src/connectors/openapi/schema.js'
import { kebab } from '../src/connectors/openapi/operations.js'
import { refuses } from './__fixtures__/compile.js'
import { deskProject, deskSpec, specOf, toolIn, toolsOf } from './connectors/desk-support.js'

const answers = { responses: { '200': { description: 'ok' } } }

void test('each operation becomes one tool with its name, access, method, path and input', async () => {
  const tools = await toolsOf(deskSpec)
  assert.deepEqual([...tools.keys()], ['create-ticket', 'get-ticket', 'close-ticket'])
  const made = toolIn(tools, 'create-ticket')
  assert.deepEqual(
    [made.source, made.access, made.method, made.path, made.description],
    ['openapi', 'write', 'POST', '/tickets', 'Opens a ticket.'],
  )
  assert.deepEqual(made.input, {
    type: 'object',
    required: ['subject'],
    additionalProperties: false,
    properties: {
      subject: { type: 'string' },
      priority: { type: 'string', enum: ['low', 'high'], default: 'low' },
    },
  })
  const found = toolIn(tools, 'get-ticket')
  assert.deepEqual([found.access, found.method, found.path], ['read', 'GET', '/tickets/{id}'])
  assert.deepEqual(found.input, {
    type: 'object',
    required: ['id'],
    additionalProperties: false,
    properties: { id: { type: 'string' }, expand: { type: 'string', enum: ['notes'] } },
  })
})

void test('each tool carries the output of its operation, its description and a hash', async () => {
  const tools = await toolsOf(deskSpec)
  const output = toolIn(tools, 'get-ticket').output as {
    properties: Record<string, unknown>
    required: string[]
  }
  assert.deepEqual(output.required, ['id', 'subject'])
  assert.deepEqual(output.properties.owner, { type: ['string', 'null'] })
  const closed = toolIn(tools, 'close-ticket')
  assert.equal(closed.description, 'Closes a ticket for good.')
  assert.deepEqual(closed.output, { type: 'object', additionalProperties: false, properties: {} })
  for (const tool of tools.values()) assert.match(tool.hash, /^sha256:[0-9a-f]{64}$/u)
})

void test('AC-37: GET and HEAD are read and every other method is write', async () => {
  const methods = ['get', 'head', 'post', 'put', 'patch', 'delete', 'options', 'trace']
  const item = Object.fromEntries(methods.map((method) => [method, answers]))
  const tools = await toolsOf(specOf({ '/things': item }))
  assert.deepEqual(
    [...tools].map(([name, tool]) => `${name} ${tool.access}`),
    [
      ...['get-things read', 'head-things read', 'post-things write', 'put-things write'],
      ...['patch-things write', 'delete-things write', 'options-things write'],
      'trace-things write',
    ],
  )
})

void test('AC-37: a config line that marks an operation read stops the build', async () => {
  const project = deskProject(`, read: ['create-ticket']`)
  try {
    const { code, err } = await project.build()
    assert.equal(code, 1)
    assert.match(
      err,
      /^Connection desk in config\/connections\.ts has the setting read, but the driver openapi takes/u,
    )
  } finally {
    project.drop()
  }
})

void test('AC-36: an operation with no operationId is named by its method and its path, and builds', async () => {
  const tools = await toolsOf(specOf({ '/tickets/{id}/notes': { get: answers } }))
  const [name] = [...tools.keys()]
  assert.equal(name, 'get-tickets-id-notes')
  assert.equal(tools.get('get-tickets-id-notes')?.description, 'GET /tickets/{id}/notes')
})

void test('AC-36: two operations with one id stop the build, naming the connection and both', async () => {
  const twice = { operationId: 'getTicket', ...answers }
  const message = await refuses(
    toolsOf(
      specOf({ '/a': { get: twice }, '/b': { get: { ...twice, operationId: 'get_ticket' } } }),
    ),
    'connector-operation-clash',
  )
  assert.equal(
    message,
    'The API description of connection desk holds the operations getTicket and get_ticket, ' +
      'which would both be the tool desk/get-ticket. Rename one with rename: or leave one out ' +
      'with exclude: in config/connections.ts.',
  )
})

void test('AC-36: a rename that lands on another tool, or that is no tool name, stops the build', async () => {
  const clash = await refuses(
    toolsOf(deskSpec, { rename: { closeTicket: 'get-ticket' } }),
    'connector-rename-clash',
  )
  assert.match(clash, /^Connection desk renames the operation closeTicket to "get-ticket"/u)
  const early = await refuses(
    toolsOf(deskSpec, { rename: { createTicket: 'get-ticket' } }),
    'connector-rename-clash',
  )
  assert.match(early, /^Connection desk renames the operation createTicket to "get-ticket"/u)
  for (const to of ['Close Ticket', 7, 'x'.repeat(65)]) {
    await refuses(toolsOf(deskSpec, { rename: { closeTicket: to } }), 'connector-rename-bad')
  }
})

void test('AC-36: an exclude or a rename naming an operation that does not exist stops the build', async () => {
  const excluded = await refuses(
    toolsOf(deskSpec, { exclude: ['deleteTicket'] }),
    'connector-operation-unknown',
  )
  assert.equal(
    excluded,
    'Connection desk names "deleteTicket" under exclude: in config/connections.ts, but its API ' +
      'description holds no operation of that name. It holds create-ticket, get-ticket, ' +
      'close-ticket. Fix the name, or remove it.',
  )
  const renamed = await refuses(
    toolsOf(specOf({}), { rename: { gone: 'here' } }),
    'connector-operation-unknown',
  )
  assert.match(renamed, /under rename: .* It holds no operations\./u)
})

void test('AC-36: a schema reference that loops stops the build, and an operation with no usable name does', async () => {
  const node = { type: 'object', properties: { next: { $ref: '#/components/schemas/Node' } } }
  const looping = specOf(
    {
      '/nodes': {
        get: { responses: { '200': { content: { 'application/json': { schema: node } } } } },
      },
    },
    { components: { schemas: { Node: node } } },
  )
  const loop = await refuses(toolsOf(looping), 'connector-ref-loop')
  assert.match(loop, /^The API description of connection desk holds the reference/u)
  const nameless = await refuses(
    toolsOf(specOf({ '/x': { get: { operationId: '123', ...answers } } })),
    'connector-operation-no-name',
  )
  assert.match(nameless, /^The operation "123" in the API description of connection desk/u)
  await refuses(
    toolsOf(specOf({ [`/${'x'.repeat(70)}`]: { get: answers } })),
    'connector-operation-no-name',
  )
})

void test('exclude leaves an operation out and rename gives it another name, by either of its names', async () => {
  const choices = { exclude: ['close-ticket'], rename: { createTicket: 'open-ticket' } }
  const tools = await toolsOf(deskSpec, choices)
  assert.deepEqual([...tools.keys()], ['open-ticket', 'get-ticket'])
  assert.equal(tools.get('open-ticket')?.access, 'write')
  const plain = await toolsOf(deskSpec)
  assert.notEqual(tools.get('open-ticket')?.hash, plain.get('create-ticket')?.hash)
})

void test('the input holds path and query parameters and the body, and a body that clashes sits under body', async () => {
  const body = (schema: object) => ({ required: true, content: { 'application/json': { schema } } })
  const shared = [
    { name: 'id', in: 'path', schema: { type: 'integer' } },
    { name: 'trace', in: 'header', schema: { type: 'string' } },
    { name: 'limit', in: 'query', schema: { type: 'integer' } },
    'odd',
  ]
  const put = {
    parameters: [{ name: 'limit', in: 'query', required: true }, { in: 'query' }],
    requestBody: body({ type: 'object', required: ['id'], properties: { id: { type: 'string' } } }),
  }
  const form = {
    content: {
      'application/x-www-form-urlencoded; charset=utf-8': {
        schema: { type: 'object', required: ['a'], properties: { a: { type: 'string' } } },
      },
    },
  }
  const paths = {
    '/things/{id}': {
      parameters: shared,
      put,
      post: { requestBody: body({ type: 'array' }) },
      patch: { requestBody: form },
      delete: { requestBody: { content: { 'text/plain': {} } } },
    },
  }
  const tools = await toolsOf(specOf(paths))
  assert.deepEqual(tools.get('put-things-id')?.input, {
    type: 'object',
    required: ['id', 'limit', 'body'],
    additionalProperties: false,
    properties: {
      id: { type: 'integer' },
      limit: {},
      body: { type: 'object', required: ['id'], properties: { id: { type: 'string' } } },
    },
  })
  const post = tools.get('post-things-id')?.input as { properties: Record<string, unknown> }
  assert.deepEqual(post.properties.body, { type: 'array' })
  const patch = tools.get('patch-things-id')?.input as { required: string[]; properties: object }
  assert.deepEqual([patch.required, Object.keys(patch.properties)], [['id'], ['id', 'limit', 'a']])
  const gone = tools.get('delete-things-id')?.input as { properties: object }
  assert.deepEqual(Object.keys(gone.properties), ['id', 'limit'])
})

void test('the output is the first 2xx answer with a JSON body', async () => {
  const json = (schema: object) => ({ content: { 'application/vnd.desk+json': { schema } } })
  const responses = {
    default: json({ type: 'string' }),
    '404': json({ type: 'null' }),
    '204': {},
    '201': json({ type: 'array' }),
    '200': { content: { 'text/html': {} } },
  }
  const tools = await toolsOf(specOf({ '/a': { get: { responses } }, '/b': { get: {} }, '/c': 7 }))
  assert.deepEqual(tools.get('get-a')?.output, { type: 'array' })
  assert.deepEqual(tools.get('get-b')?.output, {
    type: 'object',
    additionalProperties: false,
    properties: {},
  })
  assert.equal(tools.size, 2)
})

void test('a schema of OpenAPI 3.0 becomes JSON Schema 2020-12, and its values stay as written', () => {
  assert.deepEqual(
    jsonSchema({
      type: 'object',
      nullable: true,
      xml: { name: 'x' },
      properties: {
        nullable: {
          type: 'integer',
          minimum: 1,
          exclusiveMinimum: true,
          maximum: 9,
          exclusiveMaximum: false,
        },
        open: { type: 'number', exclusiveMaximum: true, minimum: 2, exclusiveMinimum: 3 },
        list: { type: 'array', nullable: false, items: [{ type: 'string', nullable: true }] },
      },
      example: { nullable: true },
      enum: [{ nullable: true }],
      $defs: 7,
    }),
    {
      type: ['object', 'null'],
      properties: {
        nullable: { type: 'integer', exclusiveMinimum: 1, maximum: 9 },
        open: { type: 'number', minimum: 2, exclusiveMinimum: 3 },
        list: { type: 'array', items: [{ type: ['string', 'null'] }] },
      },
      example: { nullable: true },
      enum: [{ nullable: true }],
      $defs: 7,
    },
  )
  assert.deepEqual([jsonSchema(7), jsonSchema(null)], [7, null])
  assert.equal(kebab('GET /v1/tickets/{ticket_id}'), 'get-v1-tickets-ticket-id')
})

void test('AC-35: two builds of the same description write the same tools and the same types, byte for byte', async () => {
  const project = deskProject()
  try {
    const first = await project.build()
    assert.equal(first.code, 0, first.err)
    const files = ['.baori/tools.json', '.baori/tools.d.ts']
    const before = files.map(project.file)
    const checked = checkTools(JSON.parse(before[0] ?? ''))
    assert.ok(checked.ok)
    assert.deepEqual(Object.keys(checked.value.tools), [
      'desk/close-ticket',
      'desk/create-ticket',
      'desk/get-ticket',
    ])
    assert.match(before[1] ?? '', /readonly "desk\/get-ticket": \{/u)
    assert.equal((await project.build()).code, 0)
    assert.deepEqual(files.map(project.file), before)
    assert.equal(first.out.includes('desk'), false)
  } finally {
    project.drop()
  }
})

void test('AC-41: an operation answering a file gives its text and media type as content and mediaType', async () => {
  const file = {
    get: {
      operationId: 'download',
      responses: {
        '200': {
          description: 'The file.',
          content: { 'text/plain': { schema: { type: 'string' } } },
        },
        '302': { description: 'Where to download it.' },
      },
    },
  }
  const tools = await toolsOf(specOf({ '/files/{id}/content': file }))
  assert.deepEqual(toolIn(tools, 'download').output, {
    type: 'object',
    additionalProperties: false,
    required: ['content', 'mediaType'],
    properties: { content: { type: 'string' }, mediaType: { type: 'string' } },
  })
})
