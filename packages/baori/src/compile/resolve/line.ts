import { Approval } from '../../steps/Approval.js'
import { Notification } from '../../steps/Notification.js'
import { notAStep } from '../../errors/declarations.js'
import type { NodeKind } from '../../flow/nodes.js'
import { resolveKnowledge } from '../memory/resolve-knowledge.js'
import { resolveMemory } from '../memory/resolve-memory.js'
import { resolveApproval } from './approval.js'
import { resolveGate } from './gate.js'
import { resolveLoop } from './loop/loop.js'
import { resolveResearch } from './loop/research.js'
import { resolveNotify } from './notify.js'
import { resolveParallel } from './parallel.js'
import type { Request, Resolved } from './request.js'
import { resolveStep } from './step.js'
import { resolveWait } from './wait/wait.js'

type Resolver = (request: Request) => Resolved

function approval(request: Request): Resolved {
  const { instance, where } = request.line
  if (instance instanceof Approval) return resolveApproval(request, instance)
  throw notAStep(where.cls)
}

function notify(request: Request): Resolved {
  const { instance, where } = request.line
  if (instance instanceof Notification) return resolveNotify(request, instance)
  throw notAStep(where.cls)
}

const resolvers: Readonly<Record<NodeKind, Resolver>> = {
  step: resolveStep,
  parallel: resolveParallel,
  each: resolveLoop,
  reduce: resolveLoop,
  research: resolveResearch,
  gate: resolveGate,
  wait: resolveWait,
  approval,
  notify,
  memory: resolveMemory,
  knowledge: resolveKnowledge,
}

/** Resolves one line of the flow by its kind. */
export function resolveLine(request: Request): Resolved {
  return resolvers[request.line.node.kind](request)
}
