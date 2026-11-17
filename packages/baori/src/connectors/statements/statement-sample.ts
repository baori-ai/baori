import type { Connection } from '@baori/contract'

import type { ToolEntries } from '../compile-tools.js'
import { MYSQL_TYPES, SQL_TYPES } from './statement-types.js'
import { statementTools } from './statement-tools.js'

const limits = { maxRows: 5, maxBytes: 65_536, timeout: '5s' }

const columnsOf = (types: readonly string[]): Record<string, Record<string, string>> =>
  Object.fromEntries(types.map((type) => [`a_${type}`, { type, dataClass: 'internal' }]))

function sample(driver: 'postgres' | 'mysql'): Connection {
  const columns = columnsOf(driver === 'mysql' ? MYSQL_TYPES : SQL_TYPES)
  const mark = driver === 'mysql' ? '?' : '$1'
  return {
    driver,
    env: [],
    settings: {
      statements: {
        'with-examples': {
          access: 'read',
          sql: `SELECT a_text, a_integer FROM sample WHERE a_text = ${mark}`,
          params: [{ name: 'word', type: 'text' }],
          columns: { a_text: columns.a_text ?? {}, a_integer: columns.a_integer ?? {} },
          examples: [{ a_text: 'one', a_integer: 1 }],
          ...limits,
        },
        'every-type': { access: 'read', sql: 'SELECT * FROM sample', columns, ...limits },
        'write-one': {
          access: 'write',
          sql: `UPDATE sample SET a_boolean = ${mark}`,
          params: [{ name: 'flag', type: 'boolean' }],
          ...limits,
        },
      },
    },
  }
}

/**
 * The tools of a sample postgres or mysql connection, for the conformance suite to call a
 * statements package's fake with: a read with example rows, a read of a column of every type and
 * a write.
 */
export function sampleStatementTools(driver = 'postgres'): ToolEntries {
  return statementTools('sample', sample(driver === 'mysql' ? 'mysql' : 'postgres'))
}
