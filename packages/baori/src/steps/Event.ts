import { camelCase, sentenceCase } from '../names.js'
import type { Schema } from './types.js'

/** Something that happened outside, waited for with waitFor after the first slice. */
export class Event {
  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  readonly source: string | undefined = undefined
  readonly payload: Schema | undefined = undefined
}
