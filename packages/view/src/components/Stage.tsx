import { useMemo, useRef, type ReactElement } from 'react'

import type { Sentences } from '../diagram/explain.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { stagedGraph } from '../diagram/stage/stubs.js'
import { useCamera } from '../hooks/use-camera.js'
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
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
}

export const Stage = (props: StageProps): ReactElement => {
  const { run, panel } = props
  const open = panel !== undefined
  const graph = useMemo(() => (open ? stagedGraph(props.graph) : props.graph), [props.graph, open])
  const stage = useRef<HTMLElement>(null)
  const aim = activePath(run) ?? panel
  const { frame, offStage, dragging, moves } = useCamera(stage, graph, {
    aim,
    fitted: !open,
  })
  return (
    <section
      className={`stage ${dragging ? 'is-dragging' : ''} ${offStage ? 'has-off-stage' : ''}`}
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
          run={run}
          live={props.live}
          onOpen={props.onOpen}
          onExpand={props.onExpand}
          panel={panel}
          sentences={props.sentences}
        />
      </CameraView>
      {offStage ? <StageHint /> : null}
    </section>
  )
}
