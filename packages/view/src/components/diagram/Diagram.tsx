import type { ReactElement, ReactNode } from 'react'

import { lineState } from '../../diagram/edges.js'
import type { Sentences } from '../../diagram/explain.js'
import { spotClass, type Journey } from '../../diagram/journey/spot.js'
import type { GraphEdge, GraphNode, PlanGraph } from '../../diagram/plan-graph.js'
import { stubLine } from '../../diagram/stage/stubs.js'
import type { RunState } from '../../state/run-state.js'
import { EdgeLine } from './EdgeLine.js'
import { NodeOf } from './NodeOf.js'
import { StubLine } from './StubLine.js'

export interface DiagramProps {
  readonly graph: PlanGraph
  readonly run: RunState
  readonly live: boolean
  readonly panel?: string | undefined
  readonly sentences?: Sentences | undefined
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
  readonly journey?: Journey | undefined
  readonly children?: ReactNode
}

const isTechnicalEdge = ({ kind }: GraphEdge): boolean => kind !== 'flow'
const isTechnicalNode = ({ kind }: GraphNode): boolean => kind === 'tool' || kind === 'channel'

/** A faded step is context while another speaks: inactive, so it takes no focus or click. */
const inertWhen =
  (faded: boolean) =>
  (element: SVGGElement | null): void => {
    element?.toggleAttribute('inert', faded)
  }

export const Diagram = (props: DiagramProps): ReactElement => {
  const { graph, run, live, sentences, journey } = props
  const plain = sentences !== undefined
  const edges = plain ? graph.edges.filter((edge) => !isTechnicalEdge(edge)) : graph.edges
  const stubs = plain ? [] : (graph.stubs ?? [])
  const nodes = plain ? graph.nodes.filter((node) => !isTechnicalNode(node)) : graph.nodes
  return (
    <svg
      className={`diagram ${plain ? 'is-explain' : ''} ${journey === undefined ? '' : 'is-journey'}`}
      data-explain={plain ? 'yes' : undefined}
      role="group"
      aria-label="The living diagram of this agent"
      width={graph.width}
      height={graph.height}
      viewBox={`0 0 ${String(graph.width)} ${String(graph.height)}`}
    >
      {edges.map((edge) => (
        <EdgeLine key={edge.id} edge={edge} state={lineState(edge, run, live)} marks={!plain} />
      ))}
      {stubs.map((stub) => (
        <StubLine key={stub.id} stub={stub} state={stubLine(stub, run, live)} />
      ))}
      {props.children}
      {nodes.map((node) =>
        journey === undefined ? (
          <NodeOf key={node.id} node={node} drawing={props} />
        ) : (
          <g
            key={node.id}
            className={`spot-node ${spotClass(node.id, journey.spotlit)}`}
            data-node={node.id}
            ref={inertWhen(spotClass(node.id, journey.spotlit) === 'is-dim')}
          >
            <NodeOf node={node} drawing={props} />
          </g>
        ),
      )}
    </svg>
  )
}
