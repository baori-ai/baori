import { notAStep } from '../../errors/declarations.js'
import { lowerFirst } from '../../names.js'
import { Agent } from '../../steps/Agent.js'
import { AiStep } from '../../steps/AiStep.js'
import { CodeStep } from '../../steps/CodeStep.js'
import { Tool } from '../../steps/Tool.js'
import { keyOrders } from '../emit/key-orders.js'
import { resolveAgentStep } from '../sub-agent.js'
import type { Target } from '../../flow/nodes.js'
import { propertyOf } from '../lines.js'
import type { Line } from '../unit.js'
import type { Wiring } from '../wire.js'
import type { Request, Resolved } from './request.js'
import { resolveAi } from './ai.js'
import { resolveCode } from './code.js'
import { resolveTool } from './tool.js'

function resolveInstance(request: Request, instance: unknown, inherited?: Wiring): Resolved {
  if (instance instanceof Tool) return resolveTool(request, instance, inherited)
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

/** A step's plan title: .title, else its title with the line's own tries and fallback. */
function titleOf(line: Line, fallback?: Line): string {
  const { node, where } = line
  if (node.title !== undefined) return where.title
  const tries = (node.tries ?? 0) > 1 ? `, ${String(node.tries)} tries` : ''
  const other = fallback === undefined ? '' : `, or ${lowerFirst(fallback.where.title)}`
  return `${where.title}${tries}${other}`
}

/** Resolves a step line and its .orUse fallback, which inherits the line's wiring. */
export function resolveStep(request: Request): Resolved {
  const owner = resolveInstance(request, request.line.instance)
  const target = request.line.node.fallback
  if (target === undefined) {
    return { ...owner, step: { ...owner.step, title: titleOf(request.line) } }
  }
  const line = fallbackLine(request.line, target)
  const fallback = resolveInstance({ ...request, line }, line.instance, owner.wiring)
  const kept = keyOrders[String(owner.step.kind)]?.includes('orUse') === true
  const title = titleOf(request.line, kept ? line : undefined)
  return { ...owner, step: { ...owner.step, title, orUse: fallback.step } }
}
