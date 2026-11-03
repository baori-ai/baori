import { Approval } from '../../steps/Approval.js'
import { Notification } from '../../steps/Notification.js'
import { notAStep } from '../../errors/declarations.js'
import { resolveApproval } from './approval.js'
import { resolveGate } from './gate.js'
import { resolveNotify } from './notify.js'
import { resolveParallel } from './parallel.js'
import type { Request, Resolved } from './request.js'
import { resolveStep } from './step.js'
import { resolveWait } from './wait.js'

/** Resolves one line of the flow by its kind. */
export function resolveLine(request: Request): Resolved {
  const { node, instance, where } = request.line
  switch (node.kind) {
    case 'step':
      return resolveStep(request)
    case 'parallel':
      return resolveParallel(request)
    case 'gate':
      return resolveGate(request)
    case 'wait':
      return resolveWait(request)
    case 'approval':
      if (instance instanceof Approval) return resolveApproval(request, instance)
      throw notAStep(where.cls)
    case 'notify':
      if (instance instanceof Notification) return resolveNotify(request, instance)
      throw notAStep(where.cls)
    default: {
      const unknown: never = node.kind
      return unknown
    }
  }
}
