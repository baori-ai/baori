import type { ConnectionName } from '../connections/define-connections.js'
import { resolveConnection } from '../connections/resolve.js'
import { camelCase, sentenceCase } from '../names.js'
import type { Access, Attempt, Operation, Risk, Schema, Ticket } from './types.js'

/** A lookup or an action against a system. Define only what you override. */
export class Tool {
  /** The one connection this tool reaches, from config/connections.ts, at the tool's access. */
  static readonly connection: string | undefined = undefined

  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  readonly access: Access = 'read'
  readonly input: Schema | undefined = undefined
  readonly output: Schema | undefined = undefined
  readonly service: string | undefined = undefined
  readonly risk: Risk | undefined = undefined
  readonly secrets: readonly string[] = []
  readonly unique: readonly string[] = []
  readonly tries: number | undefined = undefined
  readonly backoff: readonly number[] | undefined = undefined
  readonly timeout: string | undefined = undefined
  /** The tool starts an outside job: run gets a ticket, and returning nothing parks the run until it is answered. */
  readonly slow: boolean = false
  /**
   * A slow tool whose outside job sends no answer: how often the guard asks check whether it
   * finished, such as '5m', at least one minute, until the ticket's deadline.
   */
  readonly checkBack: string | undefined = undefined

  /**
   * The client of the tool's declared connection, in run() only: the export of app/fakes/<name>.ts
   * on fakes. Name the connection with a string literal.
   */
  // eslint-disable-next-line @typescript-eslint/no-unnecessary-type-parameters -- the caller names the client
  protected connection<T>(name: ConnectionName): T {
    return resolveConnection(name) as T
  }

  /** The work, run by the worker; never at build. A retried write sees one operation id on every attempt. */
  run?(input: never, attempt: Attempt): unknown

  /** A slow tool's check: the answer when the job its ticket names finished, nothing when it is not ready. */
  check?(input: never, context: { readonly ticket: Ticket }): unknown

  /** Asks the provider what happened to an operation whose outcome is unknown. */
  reconcile?(operation: Operation): unknown
}
