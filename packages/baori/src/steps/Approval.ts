import { camelCase, sentenceCase } from '../names.js'
import type { Via } from './types.js'

/** A person decides. Unset members come from agent.yaml, then the framework (count 1). */
export class Approval {
  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  readonly approvers: readonly string[] = []
  readonly count: number | undefined = undefined
  readonly via: Via | undefined = undefined
  readonly canChange: readonly string[] | undefined = undefined

  /** The values the approver sees and may change; they land under the approval's key. */
  show?(c: never): Readonly<Record<string, unknown>>
}
