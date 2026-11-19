import type { DataClass } from '@baori/contract'

import { wrongClass } from '../../errors/memory/lines.js'
import { noFor, noSources, sourceLooser, unknownConnection } from '../../errors/memory/knowledge.js'
import { Knowledge } from '../../knowledge/Knowledge.js'
import { Source, type SourceLine, type SourceSpec } from '../../knowledge/sources.js'
import { checkReads } from '../reads.js'
import { common, conditionOf, type Request, type Resolved } from '../resolve/request.js'
import { compact } from '../scope.js'
import { slotOf } from '../unit.js'
import { checkAboutTrust } from './about-trust.js'
import { checkGranted } from './grants.js'
import { checkPurpose } from './shape-rules.js'
import { storeName, wholeNumber } from './store.js'

const strictness: readonly DataClass[] = ['public', 'internal', 'personal', 'secret']

function knowledgeOf(request: Request): Knowledge {
  const { instance, where } = request.line
  if (instance instanceof Knowledge) return instance
  throw wrongClass(where, 'search')
}

const specOf = (line: SourceLine): SourceSpec =>
  line instanceof Source ? line.spec : { kind: 'folder', location: line }

const spoken = (spec: SourceSpec): string =>
  spec.kind === 'folder'
    ? `folder('${spec.location}')`
    : `source('${spec.connection ?? ''}', '${spec.location}')`

/** The sources of a set, each checked: a known connection, never looser than the set. */
function sourcesOf(request: Request, set: Knowledge): readonly SourceSpec[] {
  const cls = request.line.where.cls
  const from = set.from
  const lines: readonly SourceLine[] = from === undefined ? [] : Array.isArray(from) ? from : [from]
  const specs = lines.map(specOf).filter((spec) => spec.location !== '')
  if (specs.length === 0) throw noSources(cls)
  const known = request.unit.project.connections.connections
  for (const spec of specs) {
    if (spec.connection !== undefined && known[spec.connection] === undefined) {
      throw unknownConnection(cls, spec.connection)
    }
    const given = spec.dataClass
    if (given !== undefined && strictness.indexOf(given) < strictness.indexOf(set.dataClass)) {
      throw sourceLooser({ cls, source: spoken(spec), given, set: set.dataClass })
    }
  }
  return specs
}

function aboutOf(request: Request): readonly string[] | undefined {
  const { unit, line, scope } = request
  if (line.node.about === undefined) return undefined
  const { reads } = slotOf(unit, line, 'about')
  checkReads(line.where, reads, scope)
  checkAboutTrust(line.where, reads, scope.input)
  return reads
}

/** Resolves a search line into a knowledge step; its passages land under the set's key. */
export function resolveKnowledge(request: Request): Resolved {
  const { unit, line, scope } = request
  const set = knowledgeOf(request)
  const cls = line.where.cls
  const name = storeName({
    name: cls,
    packageName: (set.constructor as typeof Knowledge).packageName,
  })
  checkGranted(request, name, 'search')
  if (line.node.question === undefined) throw noFor(line.where)
  const question = slotOf(unit, line, 'for')
  checkReads(line.where, question.reads, scope)
  const about = aboutOf(request)
  const step = compact({
    ...common(line),
    kind: 'knowledge',
    set: name,
    verb: 'search',
    condition: conditionOf(request, 'when'),
    forReads: question.reads,
    aboutReads: about,
    reads: [...new Set([...question.reads, ...(about ?? [])])],
    dataClass: set.dataClass,
    sources: sourcesOf(request, set),
    maxKb: wholeNumber(cls, 'maxKb', set.maxKb),
    embedding: set.embedding,
    modelShaping: set.modelShaping === undefined ? undefined : true,
    shapingModels: set.modelShaping,
    personalEmbedding: set.personalEmbedding ? true : undefined,
    search: set.search === 'source' ? 'source' : undefined,
    purpose: checkPurpose(cls, 'Knowledge', set.purpose),
  })
  return { step, keys: [[line.where.key, undefined]] }
}
