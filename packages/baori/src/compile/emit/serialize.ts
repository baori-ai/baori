import type { Plan } from '@baori/contract'

import type { Fields } from '../scope.js'
import { keyOrders } from './key-orders.js'

const objects = ['condition', 'otherwise', 'retry', 'idempotency', 'onFailed'] as const

function ordered(fields: Fields, kind: string): Fields {
  const keys = keyOrders[kind] ?? Object.keys(fields)
  return Object.fromEntries(
    keys.filter((key) => fields[key] !== undefined).map((key) => [key, fields[key]]),
  )
}

function nested(fields: Fields): Fields {
  const inner: Record<string, unknown> = {}
  for (const name of objects) {
    const value = fields[name]
    if (typeof value === 'object' && value !== null) {
      inner[name] = ordered(value as Fields, name === 'onFailed' ? 'otherwise' : name)
    }
  }
  if (Array.isArray(fields.steps)) inner.steps = (fields.steps as Fields[]).map(serializeStep)
  if (typeof fields.orUse === 'object' && fields.orUse !== null) {
    inner.orUse = serializeStep(fields.orUse as Fields)
  }
  if (typeof fields.plan === 'object' && fields.plan !== null) {
    inner.plan = serializePlan(fields.plan as Fields)
  }
  return inner
}

/** One step with its keys, and those of every nested object, in the fixed order of its kind. */
function serializeStep(step: Fields): Fields {
  const base = ordered(step, String(step.kind))
  return { ...base, ...nested(base) }
}

/** The plan with every key in the fixed order, so equal sources give equal bytes. */
export function serializePlan(plan: Fields): Plan {
  const base = ordered(plan, 'root')
  return { ...base, ...nested(base) } as unknown as Plan
}
