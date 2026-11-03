import { camelCase, sentenceCase } from '../names.js'
import type { Schema } from './types.js'

/** A step of plain code. It reads what its .with mapping gives it. */
export class CodeStep {
  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  readonly output: Schema | undefined = undefined

  /** The work, run by the worker; never at build. */
  run?(input: never): unknown
}
