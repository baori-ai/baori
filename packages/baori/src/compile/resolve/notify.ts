import { noChannel } from '../../errors/declarations.js'
import { noDataClass } from '../../errors/narrowing.js'
import { kebabCase } from '../../names.js'
import type { Notification } from '../../steps/Notification.js'
import { checkReads } from '../reads.js'
import { compact, type Fields } from '../scope.js'
import { slotOf } from '../unit.js'
import { conditionOf, declared, type Request, type Resolved } from './request.js'

function readsOf(request: Request, notification: Notification): readonly string[] {
  if (notification.message === undefined) return []
  const { reads } = slotOf(request.unit, request.line, 'message')
  checkReads(request.line.where, reads, request.scope)
  return reads
}

function dataClassesOf(request: Request, notification: Notification, yaml: unknown): unknown {
  const own = notification.dataClasses
  if (own === undefined || !Array.isArray(yaml)) return own ?? yaml
  const both = own.filter((name) => yaml.includes(name))
  if (both.length > 0) return both
  throw noDataClass(
    declared(request, notification.constructor.name),
    kebabCase(notification.constructor.name),
  )
}

/** Resolves a notify line: channels from the class, then agent.yaml. */
export function resolveNotify(request: Request, notification: Notification): Resolved {
  const { unit, line } = request
  const name = kebabCase(notification.constructor.name)
  const entry: Fields = unit.manifest.notifications?.[name] ?? {}
  const { dataClasses, ...channels } = entry
  const via = notification.via ?? channels
  if (Object.keys(via).length === 0) {
    throw noChannel(declared(request, notification.constructor.name), name)
  }
  const step = compact({
    id: line.where.key,
    kind: 'notify',
    title: line.where.title,
    notification: name,
    condition: conditionOf(request, 'when'),
    after: line.node.after?.code,
    via,
    dataClasses: dataClassesOf(request, notification, dataClasses),
    reads: readsOf(request, notification),
  })
  return { step, keys: [[line.where.key, undefined]] }
}
