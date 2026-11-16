import { kebabCase } from '../../names.js'
import type { CodeStep } from '../../steps/CodeStep.js'
import { convertSchema } from '../convert-schema.js'
import { compact, propertiesOf, singleField } from '../scope.js'
import type { Wiring } from '../wire.js'
import { common, conditionOf, wiringOf, type Request, type Resolved } from './request.js'

/** Resolves a code step line: it reads what its .with mapping reads. */
export function resolveCode(request: Request, step: CodeStep, inherited?: Wiring): Resolved {
  const { line } = request
  const cls = step.constructor.name
  const output = convertSchema(step.output, { cls, property: 'output' }, 'output')
  const wiring = inherited ?? wiringOf(request, undefined)
  const unwrap = singleField(output)
  const fields = compact({
    ...common(line),
    kind: 'code',
    step: kebabCase(cls),
    condition: inherited === undefined ? conditionOf(request, 'when') : undefined,
    reads: wiring.reads,
    output,
    unwrap,
  })
  const schema = unwrap === undefined ? output : propertiesOf(output)[unwrap]
  return { step: fields, keys: [[line.where.key, schema]], wiring }
}
