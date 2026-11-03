import { camelCase, sentenceCase } from '../names.js'
import type { Schema } from './types.js'

/** A step a model answers. The model, prompt and skill default to agent.yaml. */
export class AiStep {
  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  readonly input: Schema | undefined = undefined
  readonly output: Schema | undefined = undefined
  readonly model: string | undefined = undefined
  readonly prompt: string | undefined = undefined
  readonly skill: string | undefined = undefined
}
