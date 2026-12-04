import { BuildError } from '../BuildError.js'

/** One grey connection dev --live stops on: what it is, which key is missing and where to get a test key. */
export interface GreyConnection {
  readonly name: string
  readonly kind: 'model' | 'tool'
  readonly missing: readonly string[]
  /** The connector package's test_key_help, when it has one. */
  readonly help?: string
}

export function devLiveGrey(grey: readonly GreyConnection[]): BuildError {
  const rows = grey.map((row) => `${row.kind} ${row.name} (${row.missing.join(', ')})`)
  const helps = grey.flatMap((row) => (row.help === undefined ? [] : [` ${row.name}: ${row.help}`]))
  return new BuildError(
    'dev-live-grey',
    `baori dev --live needs every connection it uses live green, and ${rows.join(', ')} ` +
      'is not. Set the keys in .env or the environment, then start again.' +
      (helps.length > 0 ? ` How to get a test key:${helps.join('')}` : '') +
      ' Nothing was started.',
  )
}

export function devLiveNoModels(): BuildError {
  return new BuildError(
    'dev-live-no-models',
    'baori dev --live found no .baori/models.json. Add config/models.ts, then start again.',
  )
}
