import { BuildError } from '../BuildError.js'

/** One grey connection dev --live stops on: what it is, what is missing and where to get it. */
export interface GreyConnection {
  readonly name: string
  readonly kind: 'model' | 'tool'
  readonly missing: readonly string[]
  /** The package's test_key_help, when it has one. */
  readonly help?: string
  /** How to start the server of a model on this machine, which has an address in place of a key. */
  readonly start?: string
}

export function devLiveGrey(grey: readonly GreyConnection[]): BuildError {
  const rows = grey.map((row) => `${row.kind} ${row.name} (${row.missing.join(', ')})`)
  const said = (which: 'help' | 'start', lead: string): string => {
    const words = grey.flatMap((row) => {
      const text = row[which]
      return text === undefined ? [] : [` ${row.name}: ${text}`]
    })
    return words.length > 0 ? ` ${lead}${words.join('')}` : ''
  }
  const what = grey.every((row) => row.start !== undefined) ? 'the address' : 'the keys'
  return new BuildError(
    'dev-live-grey',
    `--live needs every connection it uses live green, and ${rows.join(', ')} ` +
      `is not. Set ${what} in .env or the environment, then start again.` +
      said('start', 'How to start a local model:') +
      said('help', 'How to get a test key:') +
      ' Nothing was started.',
  )
}

export function devLiveNoModels(): BuildError {
  return new BuildError(
    'dev-live-no-models',
    '--live found no .baori/models.json. Add config/models.ts, then run the command again.',
  )
}
