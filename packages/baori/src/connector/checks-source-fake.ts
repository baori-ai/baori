import { finding, rules, type Checked, type Finding } from './checks-shape.js'
import { called, type Fake } from './fake-call.js'

type Fakes = Record<string, unknown> | undefined
type Item = Record<string, unknown>

const isObject = (value: unknown): value is Item =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const hasBody = (output: unknown, id: unknown): boolean =>
  isObject(output) &&
  Object.values(output).some((value) => typeof value === 'string' && value !== '' && value !== id)

/** A deletion flag as a source gives it: true or false, a facet object present only when deleted, or nothing. */
const flagged = (value: unknown): boolean =>
  value === undefined || typeof value === 'boolean' || isObject(value)

/** Whether a listed document was deleted: its flag is true or it carries the deleted facet. */
const deletedIn = (value: unknown): boolean => value === true || isObject(value)

/** The listed documents of a changes answer, each with its id and a true or false deleted flag. */
function listedOf(
  answer: unknown,
  changes: NonNullable<Checked['block']['source']>['changes'],
): Item[] | string {
  if (
    !isObject(answer) ||
    typeof answer[changes.next] !== 'string' ||
    answer[changes.next] === ''
  ) {
    return `the fake's first answer gives no resume marker in ${changes.next}`
  }
  const items = answer[changes.items]
  if (!Array.isArray(items) || items.length === 0) {
    return `the fake's first answer lists no document in ${changes.items}`
  }
  const listed = items.filter(isObject)
  const whole =
    listed.length === items.length &&
    listed.every((item) => typeof item[changes.id] === 'string' && flagged(item[changes.deleted]))
  if (!whole)
    return `each listed document needs its id in ${changes.id}, and in ${changes.deleted} true, false, a deleted facet or nothing`
  if (!listed.some((item) => deletedIn(item[changes.deleted]))) {
    return `the fake lists no document deleted in ${changes.deleted}, so a deletion cannot be proven`
  }
  return listed
}

/**
 * The source assertions, for a package with a source block: its fake answers the changes tool with a resume marker
 * and documents carrying a deletion flag, takes that marker back, and its read tool gives one document's body.
 */
export async function sourceAnswers(pack: Checked, fakes: Fakes): Promise<Finding[]> {
  const { source } = pack.block
  if (source === undefined) return []
  const changes = fakes?.[source.changes.tool]
  const read = fakes?.[source.read.tool]
  if (typeof changes !== 'function' || typeof read !== 'function') return []
  const wrong = (tool: string, why: string): Finding[] => [
    finding(
      rules.source,
      { name: pack.name, tool },
      `${why}. A source's fake must answer as the source does.`,
    ),
  ]
  const first = await called(changes as Fake, {})
  const listed = listedOf(first.output, source.changes)
  if (typeof listed === 'string') return wrong(source.changes.tool, listed)
  const marker = (first.output as Item)[source.changes.next]
  if ((await called(changes as Fake, { [source.changes.marker]: marker })).thrown !== undefined) {
    return wrong(source.changes.tool, 'the fake refuses the resume marker it gave')
  }
  const kept = listed.find((item) => !deletedIn(item[source.changes.deleted]))
  if (kept === undefined)
    return wrong(source.changes.tool, 'the fake lists no document that was not deleted')
  const body = await called(read as Fake, { [source.read.id]: kept[source.changes.id] })
  return hasBody(body.output, kept[source.changes.id])
    ? []
    : wrong(source.read.tool, "the fake's read gives no document body for a listed id")
}
