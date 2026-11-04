import { BuildError } from './BuildError.js'
import { listed, place, type Where } from './where.js'

/** A field asked for, at a place. */
export interface FieldAt {
  readonly where: Where
  readonly field: string
}

export function missingInput({ where, field }: FieldAt): BuildError {
  return new BuildError(
    'missing-input',
    `${where.cls} needs ${field} ${place(where)}, but no earlier step or input gives ${field}. ` +
      `Name a step's key ${field}, or give it with .with((c) => ({ ${field}: ... })).`,
  )
}

export function ambiguousInput(at: FieldAt, holders: readonly string[]): BuildError {
  const { where, field } = at
  const first = holders.slice(0, 1).join('')
  const all = holders.length === 2 ? 'both' : 'all'
  return new BuildError(
    'ambiguous-input',
    `${where.cls} needs ${field} ${place(where)}, but ${listed(holders)} ${all} hold ` +
      `${field} there. ` +
      `Pick one with .with((c) => ({ ${field}: c.${first}.${field} })).`,
  )
}

/** The types a wire would join. */
export interface Mismatch {
  readonly path: string
  readonly want: string
  readonly got: string
}

export function typeMismatch(at: FieldAt, mismatch: Mismatch): BuildError {
  const { where, field } = at
  return new BuildError(
    'type-mismatch',
    `${where.cls} needs ${field} as a ${mismatch.want} ${place(where)}, but ` +
      `${mismatch.path} is a ${mismatch.got}. Give it with .with((c) => ({ ${field}: ... })), ` +
      `or change the schema.`,
  )
}

export function laterKey(where: Where, path: string): BuildError {
  const root = path.replace(/\..*$/, '')
  return new BuildError(
    'later-key',
    `${where.cls} reads ${path} ${place(where)}, but ${root} comes later in the flow. ` +
      `Read only keys of earlier lines, or move this line below ${root}.`,
  )
}

/** The sentence the guard gives too, for a hand-written plan, so it names plan ids and not classes. */
export function siblingRead(where: Where, path: string, group: string): BuildError {
  const root = path.replace(/\..*$/, '')
  const reader = where.key.charAt(0).toUpperCase() + where.key.slice(1)
  return new BuildError(
    'sibling-read',
    `${reader} reads ${root} inside the ${group} group; move it after the group`,
  )
}

export function unknownKey(where: Where, path: string): BuildError {
  const root = path.replace(/\..*$/, '')
  return new BuildError(
    'unknown-key',
    `${where.cls} reads ${path} ${place(where)}, but no step of the ${where.flow} flow has the ` +
      `key ${root}. Read input or the key of an earlier step.`,
  )
}

export function mappingFieldUnknown(at: FieldAt, wanted: readonly string[]): BuildError {
  const { where, field } = at
  return new BuildError(
    'mapping-field-unknown',
    `${where.cls} gets ${field} from its mapping ${place(where)}, but its schema has no ` +
      `${field}. Return only ${listed(wanted)} from the mapping.`,
  )
}

export function mappingFieldMissing({ where, field }: FieldAt): BuildError {
  return new BuildError(
    'mapping-field-missing',
    `${where.cls} needs ${field} ${place(where)}, but its mapping does not give it. ` +
      `Add ${field} to the object the mapping returns.`,
  )
}

export function uniqueField({ where, field }: FieldAt): BuildError {
  return new BuildError(
    'unique-field',
    `${where.cls} lists ${field} under unique, but its input ${place(where)} does not take ` +
      `${field} from the context. Give ${field} from c in the mapping, or list input fields only.`,
  )
}
