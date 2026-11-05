import { camelCase, sentenceCase } from '../names.js'
import type { Access, Attempt, Operation, Risk, Schema } from './types.js'

/** A lookup or an action against a system. Define only what you override. */
export class Tool {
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

  /** The work, run by the worker; never at build. A retried write sees one operation id on every attempt. */
  run?(input: never, attempt: Attempt): unknown

  /** Asks the provider what happened to an operation whose outcome is unknown. */
  reconcile?(operation: Operation): unknown
}
