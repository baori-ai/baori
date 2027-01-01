import type { Step } from '@baori/contract'

import type { Box, Shape } from './compose.js'
import { grouped, joined } from './plan-steps.js'
import type { Point, PlacedNode } from './layout.js'
import { sizeOf } from './sizes.js'

type NodeKind = 'entry' | 'step' | 'lanes' | 'frame' | 'tool' | 'channel' | 'output'
type EdgeKind = 'flow' | 'tool' | 'notify'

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
  readonly write?: boolean
  readonly points: readonly Point[]
}

export interface GraphStub {
  readonly id: string
  readonly kind: EdgeKind
  readonly from: string
  readonly label: string
  readonly word: 'tool' | 'channel'
  readonly lock: boolean
  readonly lines: readonly GraphEdge[]
  readonly points: readonly Point[]
  readonly end: Point
  readonly words: Point & Readonly<Record<'width' | 'height', number>>
}

export interface PlanGraph {
  readonly nodes: readonly GraphNode[]
  readonly edges: readonly GraphEdge[]
  readonly stubs?: readonly GraphStub[]
  readonly width: number
  readonly height: number
}

export const ENTRY = 'entry'
export const OUTPUT = 'output'

/** How a plan is drawn: the small agents that stand open, and the room a step's box gets on top of its own size. */
export interface Drawing {
  readonly expanded: ReadonlySet<string>
  readonly room?: ((step: Step) => number) | undefined
}

const innerOf = (
  step: Step,
  expanded: ReadonlySet<string>,
  path: string,
): readonly Step[] | undefined =>
  step.kind === 'agent' && expanded.has(path) ? step.plan.steps : undefined

export const shapeOf = (step: Step, prefix: string, drawing: Drawing): Shape => {
  const path = joined(prefix, step.id)
  const lanes = grouped(step)
  const frame = innerOf(step, drawing.expanded, path)
  if (frame !== undefined) {
    return {
      kind: 'chain',
      id: path,
      framed: true,
      children: frame.map((inner) => shapeOf(inner, path, drawing)),
    }
  }
  if (lanes !== undefined) {
    return {
      kind: step.kind === 'parallel' || step.kind === 'each' ? 'lanes' : 'chain',
      id: path,
      framed: true,
      children: lanes.map((inner) => shapeOf(inner, path, drawing)),
    }
  }
  const { width, height } = sizeOf(step)
  return { kind: 'leaf', id: path, width, height: height + (drawing.room?.(step) ?? 0) }
}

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

/** Whether a step is a loop: an each, or a reduce that carries something along. */
export const isLoop = (step: Step | undefined): boolean =>
  step?.kind === 'each' || step?.kind === 'reduce'

/** How many items of a loop the run has reached: the item keys under <loop>/ among the paths it recorded. */
export const itemCount = (loopPath: string, paths: Iterable<string>): number => {
  const items = new Set<string>()
  for (const path of paths) {
    if (!path.startsWith(`${loopPath}/`)) continue
    const [item = ''] = path.slice(loopPath.length + 1).split('.')
    items.add(item)
  }
  return items.size
}
