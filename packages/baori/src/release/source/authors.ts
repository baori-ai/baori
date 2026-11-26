/**
 * The authors of a release (AF-D78): each commit author email of the released range is matched to a person id
 * through .baori/people.json by sha256 of the lowercased, trimmed email. Only person ids and the count of authors
 * with no match enter the release; an email or a name never does.
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { readPeopleMap, type Release } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { releaseInputBroken } from '../release-errors.js'

/** Where Egret's client writes the people map; git-ignored. */
export const peoplePath = '.baori/people.json'

/** The source.authors of a release. */
export type Authors = NonNullable<Release['source']['authors']>

const textOf = (file: string): string | undefined => {
  try {
    return readFileSync(file, 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined
    throw releaseInputBroken(peoplePath, 'it is not readable')
  }
}

const parsed = (text: string): unknown => {
  try {
    return JSON.parse(text)
  } catch {
    throw releaseInputBroken(peoplePath, 'it is not JSON')
  }
}

/** The people map of a project: sha256 of an email to a person id. No file means nobody is matched. */
export function peopleOf(root: string): Readonly<Record<string, string>> {
  const text = textOf(join(root, peoplePath))
  if (text === undefined) return {}
  const read = readPeopleMap(parsed(text))
  if (!read.ok) throw releaseInputBroken(peoplePath, 'it does not match the people map schema')
  return read.value.people
}

/** The person ids of the authors and how many distinct authors matched no person. */
export function authorsOf(
  emails: readonly string[],
  people: Readonly<Record<string, string>>,
): Authors {
  const keys = new Set(emails.map((email) => digestOf(Buffer.from(email.trim().toLowerCase()))))
  const matched = [...keys].map((key) => people[key])
  const persons = new Set(matched.flatMap((person) => (person === undefined ? [] : [person])))
  return {
    persons: [...persons].sort(),
    unmatched: matched.filter((person) => person === undefined).length,
  }
}
