import { camelCase, sentenceCase } from '../names.js'
import type { DataClass, Via } from './types.js'

/** Tells people what happened. Unset channels come from agent.yaml. */
export class Notification {
  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  readonly via: Via | undefined = undefined
  readonly dataClasses: readonly DataClass[] | undefined = undefined

  /** The message; the values it reads are drawn on the living view. */
  message?(c: never): string
}
