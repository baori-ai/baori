import { BuildError } from '../BuildError.js'
import { listed, place, type Where } from '../where.js'

/** A store line whose class is not the kind its verb needs. */
export function wrongClass(where: Where, verb: string): BuildError {
  if (verb === 'search') {
    return new BuildError(
      'knowledge-wrong-class',
      `${where.cls} is searched ${place(where)}, but it does not extend Knowledge. Make it extend Knowledge.`,
    )
  }
  return new BuildError(
    'memory-wrong-class',
    `${where.cls} is used with .${verb}() ${place(where)}, but it does not extend Memory. Make it extend Memory.`,
  )
}

export function noAbout(where: Where, subject: string): BuildError {
  return new BuildError(
    'memory-no-about',
    `${where.cls} keeps one record per ${subject}, but the line ${place(where)} does not say which ` +
      `${subject}, and no earlier line of ${where.cls} does. Add .about((c) => c.input.<id>) to it; ` +
      'the subject is never chosen for you, not even the actor.',
  )
}

export function aboutNoSubject(where: Where): BuildError {
  return new BuildError(
    'memory-about-no-subject',
    `${where.cls} has no subject, so it keeps one record for the installation, and .about() ` +
      `${place(where)} names nothing. Remove .about(), or give the class a subject such as ` +
      "subject = 'customer'.",
  )
}

export function badSubject(cls: string, subject: string): BuildError {
  return new BuildError(
    'memory-bad-subject',
    `${cls} has the subject '${subject}', which is not a kind Baori can keep a record under. ` +
      'Write one lower-case word such as customer or order; thread and installation are reserved.',
  )
}

export function badName(cls: string, name: string): BuildError {
  return new BuildError(
    'store-bad-name',
    `${cls} would be granted as ${name}, which is not a name Baori can grant. Name the class as a ` +
      'noun for what is kept, such as CustomerNotes; the name conversation is reserved.',
  )
}

export function badNumber(cls: string, property: string, value: unknown): BuildError {
  return new BuildError(
    'store-bad-number',
    `${cls} has ${property} = ${String(value)}, but ${property} is a whole ` +
      `number above 0. Write it as a number, such as ${property} = 30.`,
  )
}

export function badConfigKeepDays(name: string, value: unknown): BuildError {
  return new BuildError(
    'config-bad-keep-days',
    `baori.config.ts sets memory['${name}'].keepDays = ${String(value)}, but keepDays is a whole ` +
      'number of days above 0. Write it as a number, such as keepDays: 30.',
  )
}

/** A .with, .increment or .append on a memory line that does not write. */
export function misplacedPart(where: Where, part: string, verb: string): BuildError {
  return new BuildError(
    'memory-misplaced-part',
    `.${part}() ${place(where)} applies to a remember line, but the line is a ${verb}. Move ` +
      `.${part}() to the .remember(${where.cls}) line.`,
  )
}

export function fieldUnknown(where: Where, field: string, known: readonly string[]): BuildError {
  return new BuildError(
    'memory-field-unknown',
    `${where.cls} has no field ${field}, named ${place(where)}. Name only ${listed(known, 'or')}, ` +
      'or add the field to the shape.',
  )
}

export function fieldType(where: Where, field: string, part: string): BuildError {
  const want = part === 'increment' ? 'a number' : 'a list'
  return new BuildError(
    'memory-field-type',
    `.${part}('${field}') ${place(where)} needs ${want}, but ${field} in the shape of ` +
      `${where.cls} is not one. Change the field in the shape, or name another field.`,
  )
}

/** Ruling B: an .about() that reads a value the caller wrote as free text. */
export function aboutUntrusted(where: Where, path: string): BuildError {
  return new BuildError(
    'memory-about-untrusted',
    `.about() ${place(where)} reads ${path}, which is untrusted, and only a trusted value may ` +
      'name the subject (ruling B), so a caller cannot ask for someone else. Read an id, a ' +
      'number or a fixed choice instead, or mark the input field .meta({ trusted: true }) when ' +
      'it is an id the caller cannot choose freely.',
  )
}
