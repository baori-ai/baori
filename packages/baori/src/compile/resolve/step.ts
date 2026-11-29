import { notAStep } from '../../errors/declarations.js'
import { subAgentFallback, withinNotSlow } from '../../errors/flow.js'
import { lowerFirst } from '../../names.js'
import { Agent } from '../../steps/Agent.js'
import { AiStep } from '../../steps/AiStep.js'
import { Event } from '../../steps/Event.js'
import { CodeStep } from '../../steps/CodeStep.js'
import { Tool } from '../../steps/Tool.js'
import { keyOrders } from '../emit/key-orders.js'
import { resolveAgentStep } from '../sub-agent.js'
import type { Target } from '../../flow/nodes.js'
import { propertyOf } from '../lines.js'
import type { Fields } from '../scope.js'
import type { Line, Unit } from '../unit.js'
import type { Wiring } from '../wire.js'
import type { Request, Resolved } from './request.js'
import { resolveAi } from './ai.js'
import { resolveCode } from './code.js'
import { resolveTool } from './tool.js'
import { resolveWaitFor } from './wait/wait-for.js'

function resolveInstance(request: Request, instance: unknown, inherited?: Wiring): Resolved {
  if (instance instanceof Tool) return resolveTool(request, instance, inherited)
  if (request.line.node.within !== undefined) throw withinNotSlow(request.line.where)
  if (instance instanceof AiStep) return resolveAi(request, instance, inherited)
  if (instance instanceof CodeStep) return resolveCode(request, instance, inherited)
  if (instance instanceof Agent && inherited === undefined)
    return resolveAgentStep(request, instance)
  const name = typeof instance === 'object' && instance !== null ? instance.constructor.name : 'It'
  throw notAStep(name)
}

function fallbackLine(line: Line, target: Target): Line {
  const instance = new target()
  const where = {
    ...line.where,
    cls: instance.constructor.name,
    key: propertyOf(instance, 'key'),
    title: propertyOf(instance, 'title'),
  }
  const node = { kind: 'step' as const, line: line.node.line, target }
  return { node, ref: line.ref, instance, entries: [], where }
}

/** The line's own tries above one, said only when the resolved step really carries them. */
function triesOf(line: Line, step: Fields): string {
  const { tries = 1 } = line.node
  const carried = Reflect.get(Object(step.retry), 'tries') === tries
  return tries > 1 && carried ? `, ${String(tries)} tries` : ''
}

/** A step's plan title: .title, else its title with the tries and fallback its plan step has. */
function titleOf(line: Line, step: Fields, fallback?: Line): string {
  const { node, where } = line
  if (node.title !== undefined) return where.title
  const other = fallback === undefined ? '' : `, or ${lowerFirst(fallback.where.title)}`
  return `${where.title}${triesOf(line, step)}${other}`
}

/** The class file that holds the unit's flow, relative to the project root. */
const fileOf = (unit: Unit): string => (unit.sub ? unit.project.classFile(unit.name) : unit.file)

/** Resolves a step line and its .orUse fallback, which inherits the line's wiring. */
export function resolveStep(request: Request): Resolved {
  if (request.line.instance instanceof Event) return resolveWaitFor(request, request.line.instance)
  const owner = resolveInstance(request, request.line.instance)
  const target = request.line.node.fallback
  if (target === undefined) {
    return { ...owner, step: { ...owner.step, title: titleOf(request.line, owner.step) } }
  }
  if (keyOrders[String(owner.step.kind)]?.includes('orUse') !== true) {
    throw subAgentFallback(request.line.where, target.name, fileOf(request.unit))
  }
  const line = fallbackLine(request.line, target)
  const fallback = resolveInstance({ ...request, line }, line.instance, owner.wiring)
  const title = titleOf(request.line, owner.step, line)
  return { ...owner, step: { ...owner.step, title, orUse: fallback.step } }
}
