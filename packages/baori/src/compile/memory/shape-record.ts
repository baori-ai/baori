import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import { walkPlan, type Plan } from '@baori/contract'

import { recordUnreadable, shapeChanged } from '../../errors/memory/shape.js'
import { propertiesOf, type JsonSchema } from '../scope.js'

/** The committed folder of accepted memory shapes, beside .baori/pinned. */
export const memoryFolder = '.baori/memory'

/** The last shape the build accepted for one memory. */
interface ShapeRecord {
  readonly memory: string
  readonly shape: JsonSchema
}

const typeOf = (field: JsonSchema): string => {
  const items = field.items as JsonSchema | undefined
  const own = JSON.stringify(field.type ?? 'any')
  return items === undefined ? own : `${own} of ${typeOf(items)}`
}

function readRecord(root: string, file: string): ShapeRecord | undefined {
  let text: string
  try {
    text = readFileSync(join(root, file), 'utf8')
  } catch {
    return undefined
  }
  try {
    const record = JSON.parse(text) as Partial<ShapeRecord>
    if (typeof record.shape === 'object') return record as ShapeRecord
  } catch {
    throw recordUnreadable(file)
  }
  throw recordUnreadable(file)
}

/** Refuses a field of the record that the shape renamed, dropped or retyped; says whether it grew. */
function grown(record: ShapeRecord, shape: JsonSchema, file: string): boolean {
  const now = propertiesOf(shape)
  for (const [field, was] of Object.entries(propertiesOf(record.shape))) {
    const kept = now[field]
    if (kept === undefined || typeOf(kept) !== typeOf(was)) {
      const changed = {
        field,
        was: typeOf(was),
        now: kept === undefined ? undefined : typeOf(kept),
      }
      throw shapeChanged({ cls: record.memory, file, ...changed })
    }
  }
  return Object.keys(now).length > Object.keys(propertiesOf(record.shape)).length
}

/** The memory shapes a plan uses, by memory name. */
function shapesOf(plan: Plan): Map<string, JsonSchema> {
  const shapes = new Map<string, JsonSchema>()
  walkPlan(plan, (step) => {
    if (step.kind === 'memory' && step.shape !== undefined) shapes.set(step.memory, step.shape)
  })
  return shapes
}

/**
 * Shapes only grow: each memory's shape is checked against .baori/memory/<name>.json, and the file
 * is written when it is new or the shape grew. A rename or a change of type stops the build.
 */
export function checkShapeRecords(root: string, plan: Plan): void {
  for (const [memory, shape] of shapesOf(plan)) {
    const file = `${memoryFolder}/${memory}.json`
    const record = readRecord(root, file)
    if (record !== undefined && !grown(record, shape, file)) continue
    mkdirSync(dirname(join(root, file)), { recursive: true })
    writeFileSync(join(root, file), `${JSON.stringify({ memory, shape }, null, 2)}\n`)
  }
}
