import type { Connection } from '@baori/contract'

import type { ToolEntries } from '../compile-tools.js'
import { SQL_TYPES } from './statement-checks.js'
import { statementTools } from './statement-tools.js'

const columns = Object.fromEntries(
  SQL_TYPES.map((type) => [`a_${type}`, { type, dataClass: 'internal' }]),
)

const limits = { maxRows: 5, maxBytes: 65_536, timeout: '5s' }

const sample: Connection = {
  driver: 'postgres',
  env: [],
  settings: {
    statements: {
      'with-examples': {
        access: 'read',
        sql: 'SELECT a_text, a_integer FROM sample WHERE a_text = $1',
        params: [{ name: 'word', type: 'text' }],
        columns: { a_text: columns.a_text ?? {}, a_integer: columns.a_integer ?? {} },
        examples: [{ a_text: 'one', a_integer: 1 }],
        ...limits,
      },
      'every-type': { access: 'read', sql: 'SELECT * FROM sample', columns, ...limits },
      'write-one': {
        access: 'write',
        sql: 'UPDATE sample SET a_boolean = $1',
        params: [{ name: 'flag', type: 'boolean' }],
        ...limits,
      },
    },
  },
}

/**
 * The tools of a sample postgres connection, for the conformance suite to call a statements
 * package's fake with: a read with example rows, a read of a column of every type and a write.
 */
export function sampleStatementTools(): ToolEntries {
  return statementTools('sample', sample)
}
