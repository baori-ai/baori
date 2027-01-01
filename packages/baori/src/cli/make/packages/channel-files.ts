import { connectorFiles, type Scaffold } from '../connector-files.js'

const json = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`

const sendTool = {
  operation: 'sendMessage',
  access: 'write',
  scopes: ['messages:write'],
  idempotency: { accepted: false },
  required: ['to', 'text'],
  fields: { id: 'internal', text: 'personal', to: 'personal' },
  addresses: { to: 'to' },
  says: { field: 'text' },
}

const operation = {
  operationId: 'sendMessage',
  summary: 'Sends one message to one address.',
  requestBody: {
    required: true,
    content: {
      'application/json': {
        schema: {
          type: 'object',
          required: ['to', 'text'],
          additionalProperties: false,
          properties: { to: { type: 'string' }, text: { type: 'string' } },
        },
      },
    },
  },
  responses: {
    200: {
      description: 'The message was taken.',
      content: {
        'application/json': {
          schema: {
            type: 'object',
            required: ['id'],
            additionalProperties: false,
            properties: { id: { type: 'string' } },
          },
        },
      },
    },
  },
}

const fake = "export default {\n  'send-message': () => ({ id: 'message_1' }),\n}\n"

const parsed = (text: string | undefined): Record<string, unknown> =>
  JSON.parse(text ?? '{}') as Record<string, unknown>

/** The files of a channel: a connector package whose one tool sends a message, marked as a write. */
export function channelFiles(scaffold: Scaffold): Record<string, string> {
  const files = connectorFiles(scaffold)
  const manifest = parsed(files['package.json'])
  const block = manifest.baori as Record<string, unknown>
  return {
    ...files,
    'package.json': json({
      ...manifest,
      baori: { ...block, scopes: ['messages:write'], tools: { 'send-message': sendTool } },
    }),
    'openapi.json': json({
      ...parsed(files['openapi.json']),
      paths: { '/messages': { post: operation } },
    }),
    'fake.js': fake,
    'README.md': (files['README.md'] ?? '').replace(
      '| `get-item` | read | Reads one item by its id. |',
      '| `send-message` | write | Sends one message to one address. |',
    ),
  }
}
