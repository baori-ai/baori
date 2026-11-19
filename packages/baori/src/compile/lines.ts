import { duplicateId, duplicateKey, reservedKey, twoWaits } from '../errors/flow.js'
import { loopKeyClash } from '../errors/loops/loops.js'
import type { Where } from '../errors/where.js'
import type { FlowNode } from '../flow/nodes.js'
import { storeKey } from '../memory/store-key.js'
import { connectorToolName } from '../steps/connector-tool.js'
import { capital, pascalCase, sentenceCase, spoken } from '../names.js'
import { conditionWords, givenWords } from './condition/words.js'
import { refOf } from './evaluate/slots.js'
import type { Evaluation } from './evaluate/outcome.js'
import { evaluationOf, type Line, type Unit } from './unit.js'

const verbs: Readonly<Record<string, string>> = {
  gate: 'stopUnless',
  wait: 'wait',
  parallel: 'parallel',
}

/** A string property of a class instance, such as its key or title. */
export function propertyOf(instance: object | undefined, name: 'key' | 'title'): string {
  const value: unknown = instance === undefined ? undefined : Reflect.get(instance, name)
  return typeof value === 'string' ? value : ''
}

function gateCondition(unit: Unit, node: FlowNode, ref: string): Evaluation {
  const where = { cls: 'stopUnless', title: 'Stop', key: 'unless', line: node.line, flow: unit.cls }
  return evaluationOf(unit, `${ref}/when`, where)
}

type Named = Pick<Where, 'key' | 'title'>

function gateNamed(unit: Unit, node: FlowNode, ref: string): Named {
  const condition = gateCondition(unit, node, ref)
  const key = node.id ?? `unless${condition.reads.map(pascalCase).join('')}`
  const words = givenWords(node) ?? conditionWords(condition.source)
  return { key, title: node.title ?? (words === undefined ? 'Stop' : `Stop unless ${words}`) }
}

function waitNamed(node: FlowNode): Named {
  const pause = node.pause?.for?.words ?? `until ${node.pause?.until ?? ''}`
  return { key: node.id ?? 'wait', title: node.title ?? `Wait ${pause}` }
}

function storeNamed(node: FlowNode, instance: object | undefined): Named {
  const verb = node.verb ?? 'recall'
  const cls = instance?.constructor.name ?? ''
  return {
    key: storeKey(node, propertyOf(instance, 'key')),
    title: node.title ?? `${capital(verb)} ${spoken(cls)}`,
  }
}

/** The words of a tool a loop reads its items from: search issues for tracker/search-issues. */
function sourceSpoken(source: object): string {
  const name: unknown = connectorToolName(source) ?? Reflect.get(source, 'name')
  return String(name).split('/').pop()?.replaceAll('-', ' ') ?? ''
}

/** A loop's title in the words of the design: for each, or go through, carrying something along. */
function loopNamed(unit: Unit, node: FlowNode, ref: string): Named {
  const key = node.id ?? node.kind
  const where = { cls: node.kind, title: key, key, line: node.line, flow: unit.cls }
  const list =
    node.source === undefined
      ? spoken((evaluationOf(unit, `${ref}/list`, where).reads[0] ?? key).replace(/^input\./, ''))
      : sourceSpoken(node.source)
  const titles: Readonly<Record<string, string>> = {
    each: `For each of ${list}`,
    research: `Research ${list}`,
  }
  const title = titles[node.kind] ?? `Go through ${list}, carrying something along`
  return { key, title: node.title ?? title }
}

const loopKinds: ReadonlySet<string> = new Set(['each', 'reduce', 'research'])

function named(unit: Unit, line: Omit<Line, 'where'>): Named {
  const { node, instance, ref } = line
  if (node.kind === 'gate') return gateNamed(unit, node, ref)
  if (loopKinds.has(node.kind)) return loopNamed(unit, node, ref)
  if (node.kind === 'wait') return waitNamed(node)
  if (node.kind === 'memory' || node.kind === 'knowledge') return storeNamed(node, instance)
  const key = node.id ?? propertyOf(instance, 'key')
  const fallback = instance === undefined ? sentenceCase(key) : propertyOf(instance, 'title')
  return { key, title: node.title ?? fallback }
}

function lineOf(unit: Unit, node: FlowNode, parent?: number): Line {
  const ref = refOf(unit.prefix, node, parent)
  const instance = node.target === undefined ? undefined : new node.target()
  const entries = (node.entries ?? []).map((entry) => lineOf(unit, entry, node.line))
  const draft = { node, ref, instance, entries }
  const cls = instance === undefined ? (verbs[node.kind] ?? node.kind) : instance.constructor.name
  const where = { cls, line: parent ?? node.line, flow: unit.cls, ...named(unit, draft) }
  return { ...draft, where }
}

/** Every line and entry, in flow order. */
export function flatLines(lines: readonly Line[]): Line[] {
  return lines.flatMap((line) => [line, ...flatLines(line.entries)])
}

function checkIds(unit: Unit, lines: readonly Line[]): void {
  const waits = lines.filter((line) => line.node.kind === 'wait' && line.node.renamed !== true)
  if (waits.length > 1)
    throw twoWaits(
      unit.cls,
      waits.map((line) => line.node.line),
    )
  const seen = new Map<string, number>()
  for (const line of flatLines(lines)) {
    if (line.where.key === 'actor') throw reservedKey(line.where)
    const first = seen.get(line.where.key)
    if (first === undefined) {
      seen.set(line.where.key, line.where.line)
      continue
    }
    if (line.node.kind === 'each' || line.node.kind === 'reduce') {
      throw loopKeyClash(line.where, `which line ${String(first)} already uses`)
    }
    throw line.node.renamed === true
      ? duplicateId(line.where, first)
      : duplicateKey(line.where, first)
  }
}

/** The flow's lines with their ids and titles, refusing two lines with one id. */
export function linesOf(unit: Unit, nodes: readonly FlowNode[]): Line[] {
  const lines = nodes.map((node) => lineOf(unit, node))
  checkIds(unit, lines)
  return lines
}
