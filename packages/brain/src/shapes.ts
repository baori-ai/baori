/** The JSON Schema pieces the Brain's built-in tools share. */
export const text = { type: 'string', minLength: 1, maxLength: 128 } as const
const count = { type: 'integer', minimum: 0 } as const
export const nothing = { type: 'object', additionalProperties: false, properties: {} } as const
export const group = {
  type: 'string',
  enum: ['market', 'offer', 'customers', 'work', 'money', 'people', 'numbers', 'rules'],
} as const

export const happening = {
  type: 'object',
  required: ['id', 'tool', 'sourceId', 'at', 'from', 'what', 'touches'],
  properties: {
    id: text,
    tool: text,
    sourceId: text,
    at: { type: 'string', format: 'date-time' },
    from: { type: 'object', required: ['kind', 'name'], properties: { kind: text, name: text } },
    what: text,
    touches: { type: 'array', items: { type: 'object' } },
    handler: text,
  },
} as const

export const stuckRow = {
  type: 'object',
  required: ['id', 'kind', 'group', 'state', 'days'],
  additionalProperties: false,
  properties: { id: text, kind: text, group, state: text, days: count },
} as const

export const unhandledRow = {
  type: 'object',
  required: ['kind', 'what', 'count'],
  additionalProperties: false,
  properties: { kind: text, what: text, count },
} as const

export const measures = {
  type: 'object',
  required: ['groups', 'kinds', 'stuck', 'unhandled', 'queued', 'joinFlags'],
  additionalProperties: false,
  properties: {
    groups: {
      type: 'array',
      items: {
        type: 'object',
        required: ['group', 'count'],
        properties: { group, count },
      },
    },
    kinds: {
      type: 'array',
      items: {
        type: 'object',
        required: ['kind', 'group', 'count', 'states'],
        properties: {
          kind: text,
          group,
          count,
          states: {
            type: 'array',
            items: {
              type: 'object',
              required: ['state', 'count'],
              properties: { state: text, count },
            },
          },
        },
      },
    },
    stuck: count,
    unhandled: count,
    queued: count,
    joinFlags: count,
  },
} as const

export const filed = {
  type: 'object',
  required: ['status'],
  additionalProperties: false,
  properties: {
    status: { type: 'string', enum: ['filed', 'duplicate', 'failed'] },
    things: count,
    created: count,
    linked: count,
    code: { type: 'string', maxLength: 64 },
  },
} as const
