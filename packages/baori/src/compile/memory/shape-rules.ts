import { fieldRequired, freeText, noPurpose } from '../../errors/memory/shape.js'
import { propertiesOf, requiredOf, type JsonSchema } from '../scope.js'

const bounded = ['maxLength', 'enum', 'const', 'format', 'pattern']

function isFreeText(field: JsonSchema): boolean {
  return field.type === 'string' && !bounded.some((key) => key in field)
}

/** Refuses a class with no purpose sentence. */
export function checkPurpose(cls: string, kind: 'Memory' | 'Knowledge', purpose: unknown): string {
  if (typeof purpose === 'string' && purpose.trim() !== '') return purpose
  throw noPurpose(cls, kind)
}

/**
 * Refuses a shape a subject seen for the first time cannot be read from, or one whose free text
 * has no length limit; a list of text is checked one level in.
 */
export function checkShape(cls: string, shape: JsonSchema): void {
  const required = requiredOf(shape)
  for (const [name, field] of Object.entries(propertiesOf(shape))) {
    if (required.includes(name) && !('default' in field)) throw fieldRequired(cls, name)
    const items = field.items as JsonSchema | undefined
    if (isFreeText(field) || (items !== undefined && isFreeText(items))) throw freeText(cls, name)
  }
}
