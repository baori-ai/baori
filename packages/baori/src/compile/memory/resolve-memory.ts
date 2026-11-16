import {
  aboutNoSubject,
  badSubject,
  fieldType,
  fieldUnknown,
  misplacedPart,
  noAbout,
  wrongClass,
} from '../../errors/memory/lines.js'
import { Memory } from '../../memory/Memory.js'
import { convertSchema } from '../convert-schema.js'
import { checkReads } from '../reads.js'
import { common, conditionOf, type Request, type Resolved } from '../resolve/request.js'
import { compact, propertiesOf, type JsonSchema } from '../scope.js'
import { slotOf } from '../unit.js'
import { checkAboutTrust } from './about-trust.js'
import { checkGranted } from './grants.js'
import { checkPurpose, checkShape } from './shape-rules.js'
import { configuredKeepDays, kindPattern, storeName, wholeNumber } from './store.js'

const reservedKinds = ['thread', 'installation']
const DEFAULT_KEEP_DAYS = 365

interface Subject {
  readonly kind?: string
  readonly reads?: readonly string[]
}

function memoryOf(request: Request): Memory {
  const { instance, where, node } = request.line
  if (instance instanceof Memory) return instance
  throw wrongClass(where, node.verb ?? 'recall')
}

function subjectOf(request: Request, memory: Memory, name: string): Subject {
  const { unit, line, scope } = request
  const kind = memory.subject
  if (kind === undefined) {
    if (line.node.about !== undefined) throw aboutNoSubject(line.where)
    return {}
  }
  if (!kindPattern.test(kind) || reservedKinds.includes(kind)) {
    throw badSubject(line.where.cls, kind)
  }
  if (line.node.about === undefined) {
    const earlier = scope.subjects?.get(name)
    if (earlier === undefined) throw noAbout(line.where, kind)
    return { kind, reads: earlier }
  }
  const { reads } = slotOf(unit, line, 'about')
  checkReads(line.where, reads, scope)
  checkAboutTrust(line.where, reads, scope.input)
  return { kind, reads }
}

const typeOf = (schema: JsonSchema | undefined): unknown => schema?.type

function checkNamed(request: Request, shape: JsonSchema, names: readonly string[]): void {
  const known = Object.keys(propertiesOf(shape))
  const unknown = names.find((field) => !known.includes(field))
  if (unknown !== undefined) throw fieldUnknown(request.line.where, unknown, known)
}

function checkTyped(request: Request, shape: JsonSchema, part: 'increment' | 'append'): void {
  const fields =
    (part === 'increment' ? request.line.node.increment : request.line.node.appendTo) ?? []
  checkNamed(request, shape, fields)
  const wanted = part === 'increment' ? ['number', 'integer'] : ['array']
  const wrong = fields.find((field) => !wanted.includes(String(typeOf(propertiesOf(shape)[field]))))
  if (wrong !== undefined) throw fieldType(request.line.where, wrong, part)
}

/** What a line writes or returns: the fields, and what its .with mapping reads. */
interface Parts {
  readonly fields: readonly string[]
  readonly reads: readonly string[]
}

function writes(request: Request, shape: JsonSchema): Parts {
  const { unit, line, scope } = request
  checkTyped(request, shape, 'increment')
  checkTyped(request, shape, 'append')
  if (line.node.map === undefined) return { fields: [], reads: [] }
  const mapping = slotOf(unit, line, 'with')
  checkReads(line.where, mapping.reads, scope)
  checkNamed(request, shape, mapping.keys)
  return { fields: mapping.keys, reads: mapping.reads }
}

function partsOf(request: Request, shape: JsonSchema): Parts {
  const { node, where } = request.line
  const verb = node.verb ?? 'recall'
  if (verb === 'remember') return writes(request, shape)
  const stray = [
    ['with', node.map],
    ['increment', node.increment],
    ['append', node.appendTo],
  ].find(([, value]) => value !== undefined)
  if (stray !== undefined) throw misplacedPart(where, String(stray[0]), verb)
  return { fields: verb === 'recall' ? Object.keys(propertiesOf(shape)) : [], reads: [] }
}

const hasPersonal = (shape: JsonSchema): boolean =>
  Object.values(propertiesOf(shape)).some((field) => field.dataClass === 'personal')

/** Resolves a recall, remember or forget line into a memory step. */
export function resolveMemory(request: Request): Resolved {
  const { line } = request
  const memory = memoryOf(request)
  const cls = line.where.cls
  const name = storeName({
    name: cls,
    packageName: (memory.constructor as typeof Memory).packageName,
  })
  checkGranted(request, name, line.node.verb ?? 'recall')
  const shape = convertSchema(memory.shape, { cls, property: 'shape' }, 'output')
  const subject = subjectOf(request, memory, name)
  const parts = partsOf(request, shape)
  const ownDays = wholeNumber(cls, 'keepDays', memory.keepDays)
  const keepDays = configuredKeepDays(request.unit.project.config, name) ?? ownDays
  const maxKb = wholeNumber(cls, 'maxKb', memory.maxKb)
  checkShape(cls, shape)
  const purpose = checkPurpose(cls, 'Memory', memory.purpose)
  const step = compact({
    ...common(line),
    kind: 'memory',
    memory: name,
    verb: line.node.verb,
    subjectKind: subject.kind,
    condition: conditionOf(request, 'when'),
    aboutReads: subject.reads,
    reads: [...new Set([...(subject.reads ?? []), ...parts.reads])],
    fields: parts.fields,
    increment: line.node.increment,
    append: line.node.appendTo,
    shape,
    keepDays: keepDays ?? (hasPersonal(shape) ? DEFAULT_KEEP_DAYS : undefined),
    maxKb,
    purpose,
  })
  const keys = line.node.verb === 'recall' ? [[line.where.key, shape] as const] : []
  const remembered = subject.reads === undefined ? undefined : ([name, subject.reads] as const)
  return { step, keys, ...(remembered === undefined ? {} : { subject: remembered }) }
}
