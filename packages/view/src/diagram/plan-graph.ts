import type { Step } from '@baori/contract'

import type { Box, Shape } from './compose.js'
import type { Point, PlacedNode } from './layout.js'
import { GAPS, SIZES } from './sizes.js'

export type NodeKind = 'entry' | 'step' | 'lanes' | 'frame' | 'tool' | 'channel' | 'output'
export type EdgeKind = 'flow' | 'tool' | 'notify'

export interface GraphNode extends PlacedNode {
  readonly kind: NodeKind
  readonly path: string
  readonly step?: Step
  readonly label?: string
  readonly collapsed?: boolean
}

export interface GraphEdge {
  readonly id: string
  readonly kind: EdgeKind
  readonly from: string
  readonly to: string
  readonly owner: string
  readonly lock: boolean
  readonly points: readonly Point[]
}

export interface PlanGraph {
  readonly nodes: readonly GraphNode[]
  readonly edges: readonly GraphEdge[]
  readonly width: number
  readonly height: number
}

export const ENTRY = 'entry'
export const OUTPUT = 'output'

const sizeOf = (step: Step): { width: number; height: number } => {
  if (step.kind === 'approval') return SIZES.approval
  if (step.kind === 'gate') return SIZES.gate
  return step.kind === 'wait' || step.kind === 'waitFor' ? SIZES.small : SIZES.step
}

const grouped = (step: Step): readonly Step[] | undefined =>
  'steps' in step ? step.steps : undefined

const innerOf = (
  step: Step,
  expanded: ReadonlySet<string>,
  path: string,
): readonly Step[] | undefined =>
  step.kind === 'agent' && expanded.has(path) ? step.plan.steps : undefined

export const shapeOf = (step: Step, prefix: string, expanded: ReadonlySet<string>): Shape => {
  const path = joined(prefix, step.id)
  const lanes = grouped(step)
  const frame = innerOf(step, expanded, path)
  if (frame !== undefined) {
    return {
      kind: 'chain',
      id: path,
      children: frame.map((inner) => shapeOf(inner, path, expanded)),
    }
  }
  if (lanes !== undefined) {
    return {
      kind: step.kind === 'parallel' ? 'lanes' : 'chain',
      id: path,
      children: lanes.map((inner) => shapeOf(inner, path, expanded)),
    }
  }
  return { kind: 'leaf', id: path, ...sizeOf(step) }
}

const joined = (prefix: string, id: string): string => (prefix === '' ? id : `${prefix}.${id}`)

export interface Known {
  readonly step: Step
  readonly collapsed: boolean
  readonly visible: string
}

export interface KnownWalk {
  readonly expanded: ReadonlySet<string>
  readonly seen: Map<string, Known>
}

export const walkKnown = (
  steps: readonly Step[],
  walk: KnownWalk,
  place: { readonly prefix: string; readonly visible?: string } = { prefix: '' },
): void => {
  for (const step of steps) {
    const path = joined(place.prefix, step.id)
    const own = place.visible ?? path
    const inner = step.kind === 'agent' ? step.plan.steps : grouped(step)
    const collapsed = step.kind === 'agent' && !walk.expanded.has(path)
    walk.seen.set(path, { step, collapsed, visible: own })
    if (step.orUse !== undefined) {
      walk.seen.set(joined(path, step.orUse.id), {
        step: step.orUse,
        collapsed: false,
        visible: own,
      })
    }
    if (inner !== undefined) {
      const below = collapsed ? own : place.visible
      walkKnown(inner, walk, { prefix: path, ...(below === undefined ? {} : { visible: below }) })
    }
  }
}

const framed = (known: Known | undefined): boolean =>
  known !== undefined && (known.step.kind === 'agent' || grouped(known.step) !== undefined)

export const padded = (box: Box, known: ReadonlyMap<string, Known>): Box => {
  const children = box.children.map((child) => padded(child, known))
  if (children.length === 0 && box.edges.length === 0) return box
  const isGroup = framed(known.get(box.id))
  const pad = isGroup ? GAPS.frame : 0
  const head = isGroup ? GAPS.label : 0
  const width = Math.max(box.width, ...children.map((child) => child.x + child.width))
  const height = Math.max(box.height, ...children.map((child) => child.y + child.height))
  return {
    ...box,
    width: width + pad * 2,
    height: height + pad * 2 + head,
    children: children.map((child) => ({ ...child, x: child.x + pad, y: child.y + pad + head })),
    edges: box.edges.map((edge) => ({
      ...edge,
      points: edge.points.map(({ x, y }) => ({ x: x + pad, y: y + pad + head })),
    })),
  }
}

export const place = (box: Box, known: ReadonlyMap<string, Known>): GraphNode => {
  const entry = known.get(box.id)
  const isLanes = box.children.length > 0 && entry?.step.kind !== 'agent'
  const kind: NodeKind = box.children.length > 0 ? (isLanes ? 'lanes' : 'frame') : 'step'
  return {
    id: box.id,
    path: box.id,
    kind,
    x: box.x,
    y: box.y,
    width: box.width,
    height: box.height,
    ...(entry === undefined ? {} : { step: entry.step, collapsed: entry.collapsed }),
  }
}

export const allBoxes = (box: Box): readonly Box[] => [box, ...box.children.flatMap(allBoxes)]

export const innerEdges = (box: Box): GraphEdge[] =>
  box.edges.map(({ from, to, points }) => ({
    id: `${from}>${to}`,
    kind: 'flow',
    from,
    to,
    owner: to,
    lock: false,
    points,
  }))
