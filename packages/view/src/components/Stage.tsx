import { useMemo, useRef, type ReactElement, type RefObject } from 'react'

import type { Sentences } from '../diagram/explain.js'
import { journeyGraph } from '../diagram/journey/journey-graph.js'
import { spotOf, type Journey, type Spot } from '../diagram/journey/spot.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { stagedGraph } from '../diagram/stage/stubs.js'
import { useCamera, type Camera } from '../hooks/use-camera.js'
import type { RunState } from '../state/run-state.js'
import { activePath } from '../state/selectors.js'
import { CameraView } from './diagram/CameraView.js'
import { Diagram } from './diagram/Diagram.js'
import { StageHint } from './diagram/StageHint.js'

export interface StageProps {
  readonly graph: PlanGraph
  readonly run: RunState
  readonly live: boolean
  readonly panel?: string | undefined
  readonly sentences?: Sentences | undefined
  readonly spot?: Spot | undefined
  readonly next?: string | undefined
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
}

const drawnGraph = (graph: PlanGraph, story: boolean, open: boolean): PlanGraph => {
  if (story) return journeyGraph(graph)
  return open ? stagedGraph(graph) : graph
}

const classOf = (flags: Readonly<Record<string, boolean>>): string =>
  ['stage', ...Object.entries(flags).flatMap(([name, on]) => (on ? [name] : []))].join(' ')

interface Picture {
  readonly graph: PlanGraph
  readonly journey: Journey | undefined
  readonly camera: Camera
}

const usePicture = (props: StageProps, stage: RefObject<HTMLElement | null>): Picture => {
  const { run, panel, spot } = props
  const open = panel !== undefined
  const story = spot !== undefined
  const graph = useMemo(() => drawnGraph(props.graph, story, open), [props.graph, story, open])
  const spotlit = spot === undefined ? undefined : spotOf(graph, spot, run)
  const camera = useCamera(stage, graph, { aim: activePath(run) ?? panel, fitted: !open, spotlit })
  return {
    graph,
    camera,
    journey: spotlit === undefined ? undefined : { spotlit, next: props.next },
  }
}

export const Stage = (props: StageProps): ReactElement => {
  const stage = useRef<HTMLElement>(null)
  const { graph, journey, camera } = usePicture(props, stage)
  const { frame, offStage, dragging, moves } = camera
  const story = journey !== undefined
  return (
    <section
      className={classOf({
        'is-journey': story,
        'is-dragging': dragging,
        'has-off-stage': offStage,
      })}
      ref={stage}
      aria-label="Diagram"
      tabIndex={0}
      onFocus={moves.onFocus}
      onKeyDown={moves.onKeyDown}
      onWheel={moves.onWheel}
      onPointerDown={moves.onPointerDown}
      onPointerMove={moves.onPointerMove}
      onPointerUp={moves.onPointerUp}
      onPointerLeave={moves.onPointerLeave}
      onClickCapture={moves.onClickCapture}
    >
      <CameraView frame={frame}>
        <Diagram
          graph={graph}
          run={props.run}
          live={props.live}
          onOpen={props.onOpen}
          onExpand={props.onExpand}
          panel={props.panel}
          sentences={props.sentences}
          journey={journey}
        />
      </CameraView>
      {offStage ? <StageHint /> : null}
    </section>
  )
}
