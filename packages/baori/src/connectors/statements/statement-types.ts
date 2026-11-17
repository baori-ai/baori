import type { Dialect } from './statement-sql.js'

/** The Postgres types a statement parameter or column may have. */
export const SQL_TYPES = [
  'text',
  'integer',
  'bigint',
  'numeric',
  'boolean',
  'date',
  'timestamptz',
  'uuid',
  'jsonb',
] as const

/** The MySQL types a statement parameter or column may have. */
export const MYSQL_TYPES = [
  'text',
  'integer',
  'bigint',
  'decimal',
  'double',
  'boolean',
  'date',
  'datetime',
  'bit',
  'binary',
  'json',
] as const

export type SqlType = (typeof SQL_TYPES)[number] | (typeof MYSQL_TYPES)[number]

export const TYPES: Readonly<Record<Dialect, readonly SqlType[]>> = {
  postgres: SQL_TYPES,
  mysql: MYSQL_TYPES,
}
