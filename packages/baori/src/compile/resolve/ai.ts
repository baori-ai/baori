import { modeBatchNotBuilt, modeBreaksLive } from '../../errors/config/models.js'
import { undeclared } from '../../errors/declarations.js'
import { kebabCase } from '../../names.js'
import type { AiStep } from '../../steps/AiStep.js'
import { convertSchema } from '../convert-schema.js'
import { compact, propertiesOf, singleField } from '../scope.js'
import type { Wiring } from '../wire.js'
import { common, conditionOf, declared, wiringOf, type Request, type Resolved } from './request.js'

interface Tier {
  readonly model?: string
  readonly skill?: string
  readonly prompt?: string
}

function tierOf(request: Request, step: AiStep, name: string): Tier {
  const entry = request.unit.manifest.steps?.[name]
  if (entry === undefined) {
    throw undeclared(declared(request, step.constructor.name), { name, section: 'steps' })
  }
  return typeof entry === 'string' ? { model: entry } : entry
}

/** Whether no field of an output schema is marked with a data class other than public. */
export function publicOutput(value: unknown): boolean {
  if (Array.isArray(value)) return value.every(publicOutput)
  if (typeof value !== 'object' || value === null) return true
  return Object.entries(value).every(
    ([key, inner]) => (key !== 'dataClass' || inner === 'public') && publicOutput(inner),
  )
}

/** The mode a step asks for, refused when it is batch or would break an answer streamed live. */
function modeOf(step: AiStep, cls: string, output: unknown): string | undefined {
  const { mode } = step
  if (mode === 'batch') throw modeBatchNotBuilt(cls)
  if (mode === 'callback' && publicOutput(output)) throw modeBreaksLive(cls, mode)
  return mode
}

/** Resolves an AI step line; one-field outputs are unwrapped. */
export function resolveAi(request: Request, step: AiStep, inherited?: Wiring): Resolved {
  const { line } = request
  const cls = step.constructor.name
  const name = kebabCase(cls)
  const tier = tierOf(request, step, name)
  const input =
    step.input === undefined
      ? undefined
      : convertSchema(step.input, { cls, property: 'input' }, 'input')
  const output = convertSchema(step.output, { cls, property: 'output' }, 'output')
  const wiring = inherited ?? wiringOf(request, input)
  const unwrap = singleField(output)
  const fields = compact({
    ...common(line),
    kind: 'ai',
    step: name,
    model: step.model ?? tier.model ?? 'default',
    prompt: step.prompt ?? tier.prompt,
    skill: step.skill ?? tier.skill,
    condition: inherited === undefined ? conditionOf(request, 'when') : undefined,
    reads: wiring.reads,
    input,
    output,
    unwrap,
    mode: modeOf(step, cls, output),
  })
  const schema = unwrap === undefined ? output : propertiesOf(output)[unwrap]
  return { step: fields, keys: [[line.where.key, schema]], wiring }
}
