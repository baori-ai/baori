import { BuildError } from '../BuildError.js'

export function noPurpose(cls: string, kind: 'Memory' | 'Knowledge'): BuildError {
  return new BuildError(
    'store-no-purpose',
    `${cls} has no purpose. Add purpose = '<one sentence saying why this ${kind.toLowerCase()} ` +
      "exists>' to the class; the evidence pack shows it.",
  )
}

export function freeText(cls: string, field: string): BuildError {
  return new BuildError(
    'memory-free-text',
    `${cls} keeps ${field} as free text with no length limit. Give it one, such as ` +
      'z.string().max(200), so the record stays within its size cap.',
  )
}

export function fieldRequired(cls: string, field: string): BuildError {
  return new BuildError(
    'memory-field-required',
    `${cls} has the field ${field} with no default and not optional, so a subject seen for the ` +
      `first time has no value for it. Make it .optional() or give it a .default(...).`,
  )
}

/** A field of a committed shape that the class no longer keeps as it was. */
export interface Changed {
  readonly cls: string
  readonly file: string
  readonly field: string
  readonly was: string
  readonly now: string | undefined
}

export function shapeChanged(changed: Changed): BuildError {
  const { cls, file, field, was, now } = changed
  const what = now === undefined ? `no ${field}` : `${field} as ${now}`
  return new BuildError(
    'memory-shape-changed',
    `${file} keeps ${field} of ${cls} as ${was}, but the class now has ${what}. Shapes only ` +
      `grow: a rename or a change of type stops the build. Put ${field} back as it was, or give ` +
      'the memory a new name to start a new record.',
  )
}

export function recordUnreadable(file: string): BuildError {
  return new BuildError(
    'memory-record-unreadable',
    `${file} is not a shape record Baori can read. Restore it from version control; it is the ` +
      'last shape the build accepted.',
  )
}
