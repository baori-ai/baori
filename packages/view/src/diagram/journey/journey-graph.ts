import type { Step } from '@baori/contract'

import { OUTPUT, type GraphEdge, type GraphNode, type PlanGraph } from '../plan-graph.js'
import { GAPS } from '../sizes.js'

const TECHNICAL = new Set<GraphNode['kind']>(['tool', 'channel'])

const rightOf = (nodes: readonly GraphNode[]): number =>
  Math.max(0, ...nodes.map(({ x, width }) => x + width))

const bottomOf = (nodes: readonly GraphNode[]): number =>
  Math.max(0, ...nodes.map(({ y, height }) => y + height))

const endingAt = (edge: GraphEdge, x: number): GraphEdge => {
  const last = edge.points.at(-1)
  if (last === undefined) return edge
  return { ...edge, points: [...edge.points.slice(0, -1), { ...last, x }] }
}

/** The story's drawing: the chain and the output, with no tool column, stub or tool line. */
export const journeyGraph = (graph: PlanGraph): PlanGraph => {
  const chain = graph.nodes.filter(({ kind }) => !TECHNICAL.has(kind) && kind !== 'output')
  const x = rightOf(chain) + GAPS.column
  const output = graph.nodes.filter(({ kind }) => kind === 'output').map((node) => ({ ...node, x }))
  const nodes = [...chain, ...output]
  const edges = graph.edges
    .filter(({ kind }) => kind === 'flow')
    .map((edge) => (edge.to === OUTPUT ? endingAt(edge, x) : edge))
  return { nodes, edges, width: rightOf(nodes), height: bottomOf(nodes) }
}

type Nested = Step & {
  readonly steps?: readonly Step[]
  readonly plan?: { readonly steps?: readonly Step[] }
}

const childrenOf = (step: Step): readonly Step[] => {
  const nested = step as Nested
  return [...(nested.steps ?? []), ...(nested.plan?.steps ?? [])]
}

/** Every sub-agent's path in a plan, so a story can draw them all open. */
export const agentPaths = (steps: readonly Step[], prefix = ''): readonly string[] =>
  steps.flatMap((step) => {
    const path = `${prefix}${step.id}`
    const inner = agentPaths(childrenOf(step), `${path}.`)
    return step.kind === 'agent' ? [path, ...inner] : inner
  })
