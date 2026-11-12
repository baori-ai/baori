import type { Fn } from '../../../flow/nodes.js'
import { Knowledge } from '../../../knowledge/Knowledge.js'
import { Memory } from '../../../memory/Memory.js'
import { Approval } from '../../../steps/Approval.js'
import { Notification } from '../../../steps/Notification.js'
import { mapParts, type Fields, type MapPart } from '../../messages.js'
import { fillByName } from '../by-name.js'
import { Stated } from '../failures.js'
import type { PathIndex, StepSlot } from '../path-index.js'
import { contextOf, readingFields, readPure, stepOf } from './request.js'

const nothing = (): undefined => undefined

function showOf(approval: Approval): Fn {
  return (c) => approval.show?.(c)
}

function messageOf(notification: Notification): Fn {
  return (c) => notification.message?.(c)
}

function byNameOf(slot: StepSlot): Fn | undefined {
  const { reads = [] } = slot.step
  const input = slot.step.input ?? slot.step.plan?.input
  if (input === undefined) return undefined
  return (c) => fillByName(input, reads, c)
}

const isPart = (value: unknown): value is MapPart => mapParts.some((part) => part === value)

/** The function behind one part of a memory or knowledge line; the guard does the rest. */
function partOf(slot: StepSlot, part: unknown): Fn {
  if (!isPart(part)) {
    throw new Stated(
      `The request for ${slot.path} names no part of the line; ask for about, with or for.`,
      false,
    )
  }
  const { about, map, question } = slot.node
  return { about, with: map, for: question }[part] ?? nothing
}

/** The one function behind a step's input, by what the step is. */
function mappingOf(slot: StepSlot, part: unknown): Fn {
  const { instance, mapping } = slot
  if (instance instanceof Memory || instance instanceof Knowledge) return partOf(slot, part)
  if (instance instanceof Approval) return instance.show === undefined ? nothing : showOf(instance)
  if (instance instanceof Notification) return messageOf(instance)
  return mapping ?? byNameOf(slot) ?? nothing
}

/** Runs one function against the real context and returns its input and reads. */
export function answerMap(index: PathIndex, body: Fields): Fields {
  const slot = stepOf(index, body)
  const reading = readPure(slot.path, mappingOf(slot, body.part), contextOf(body))
  return readingFields(reading, !(slot.instance instanceof Notification))
}
