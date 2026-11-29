import { badChangeKinds, overlappingCanChange, type Declared } from '../../errors/declarations.js'
import type { Approval, ChangeKind } from '../../steps/Approval.js'
import { declared, type Request } from './request.js'

type Kinds = Readonly<Record<string, string>>

const known = new Set<string>(['text', 'start', 'end'])
const pick = 'Give each canChange name one kind: text, start or end.'

function eachName(at: Declared, map: Kinds, allowed: readonly string[]): void {
  for (const [name, kind] of Object.entries(map)) {
    if (!allowed.includes(name)) {
      const fix = `Add ${name} to canChange, or remove it.`
      throw badChangeKinds(at, `name ${name}, which is not in canChange`, fix)
    }
    if (!known.has(kind)) throw badChangeKinds(at, `give ${name} the unknown kind ${kind}`, pick)
  }
}

function namesOf(map: Kinds, kind: string): string[] {
  return Object.keys(map).filter((name) => map[name] === kind)
}

function pairing(at: Declared, map: Kinds): void {
  for (const kind of ['start', 'end']) {
    const names = namesOf(map, kind)
    if (names.length > 1) {
      const problem = `give ${kind} to more than one name (${names.join(', ')})`
      throw badChangeKinds(at, problem, `Keep one ${kind}.`)
    }
  }
  const [start, end] = [namesOf(map, 'start')[0], namesOf(map, 'end')[0]]
  if (start === undefined && end !== undefined) {
    throw badChangeKinds(at, `mark ${end} as an end with no start`, 'Mark a start as well.')
  }
  if (end === undefined && start !== undefined) {
    throw badChangeKinds(at, `mark ${start} as a start with no end`, 'Mark an end as well.')
  }
}

/** The kinds from the class, else agent.yaml, once checked; nothing when none are set. */
export function changeKindsOf(
  request: Request,
  approval: Approval,
  entry: { readonly changeKinds?: Readonly<Record<string, ChangeKind>> },
): Readonly<Record<string, ChangeKind>> | undefined {
  const map = approval.changeKinds ?? entry.changeKinds
  if (map === undefined) return undefined
  const at = declared(request, approval.constructor.name)
  const yaml = request.unit.manifest.approvals?.[request.line.where.key]
  eachName(at, map, approval.canChange ?? yaml?.canChange ?? [])
  pairing(at, map)
  return map
}

/** The canChange names from the class, else agent.yaml, refusing a name that is inside another, such as message.subject beside message. */
export function canChangeOf(
  request: Request,
  approval: Approval,
  entry: { readonly canChange?: readonly string[] },
): readonly string[] | undefined {
  const names = approval.canChange ?? entry.canChange
  if (names === undefined) return undefined
  const sorted = [...names].sort()
  for (const [index, parent] of sorted.entries()) {
    const child = sorted.slice(index + 1).find((name) => name.startsWith(`${parent}.`))
    if (child !== undefined) {
      throw overlappingCanChange(declared(request, approval.constructor.name), parent, child)
    }
  }
  return names
}
