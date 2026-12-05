import { useMemo, useRef, type ReactElement, type ReactNode, type RefObject } from 'react'

import type { Sentences } from '../diagram/explain.js'
import { journeyGraph } from '../diagram/journey/journey-graph.js'
import { isRows, rowsLayout } from '../diagram/journey/rows.js'
import { spotOf, type Journey, type Spot, type Spotlit } from '../diagram/journey/spot.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { stagedGraph } from '../diagram/stage/stubs.js'
import { useCamera, type Camera } from '../hooks/use-camera.js'
import type { Reel } from '../hooks/use-story.js'
import type { Part } from '../state/parts/plan-parts.js'
import type { RunState } from '../state/run-state.js'
import { activePath } from '../state/selectors.js'
import { BaoWalker } from './bao/BaoWalker.js'
import { CameraView } from './diagram/CameraView.js'
import { Diagram } from './diagram/Diagram.js'
import { ON_STAGE } from './story/StageApproval.js'
import { StageHint } from './diagram/StageHint.js'

export interface StageProps {
  readonly graph: PlanGraph
  readonly run: RunState
  readonly live: boolean
  readonly panel?: string | undefined
  readonly sentences?: Sentences | undefined
  readonly spot?: Spot | undefined
  readonly next?: string | undefined
  readonly reel?: Reel | undefined
  /** Whether the story plays, so Bao's frame loop runs only then. */
  readonly playing?: boolean | undefined
  /** The plan's parts, so the story draws one row per part and numbers its steps. */
  readonly parts?: readonly Part[] | undefined
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
}

/** Where the step a person decides sits across the stage while the card is beside it. */
const ASIDE = 0.28

/** Where the last steps and the well sit across the stage while the receipt is beside them. */
const ENDING_ASIDE = 0.24

const WAITING = new Set(['decision', 'expired', 'budget'])

const acrossOf = (spot: Spot | undefined): number => {
  if (spot?.kind === 'finish') return ENDING_ASIDE
  return spot !== undefined && ON_STAGE.has(spot.kind) ? ASIDE : 0.5
}

const endingOf = ({ spot, reel }: StageProps): Journey['ending'] => {
  if (spot?.kind !== 'finish' || reel === undefined) return undefined
  return reel.completed ? 'filled' : 'stopped'
}

const NO_PARTS: readonly Part[] = []

const drawnGraph = (
  graph: PlanGraph,
  story: readonly Part[] | undefined,
  open: boolean,
): PlanGraph => {
  if (story !== undefined) return rowsLayout(journeyGraph(graph), story)
  return open ? stagedGraph(graph) : graph
}

const classOf = (flags: Readonly<Record<string, boolean>>): string =>
  ['stage', ...Object.entries(flags).flatMap(([name, on]) => (on ? [name] : []))].join(' ')

const numbersOf = (parts: readonly Part[]): ReadonlyMap<string, number> =>
  new Map(parts.flatMap((part) => part.steps.map(({ path, number }) => [path, number] as const)))

const journeyOf = (props: StageProps, spotlit: Spotlit, graph: PlanGraph): Journey => ({
  spotlit,
  next: props.next,
  ending: endingOf(props),
  numbers: numbersOf(props.parts ?? NO_PARTS),
  rows: isRows(graph) ? graph.rows : undefined,
})

interface Picture {
  readonly graph: PlanGraph
  readonly journey: Journey | undefined
  readonly camera: Camera
}

const usePicture = (props: StageProps, stage: RefObject<HTMLElement | null>): Picture => {
  const { run, panel, spot } = props
  const open = panel !== undefined
  const story = spot !== undefined
  const parts = story ? (props.parts ?? NO_PARTS) : undefined
  const graph = useMemo(() => drawnGraph(props.graph, parts, open), [props.graph, parts, open])
  const spotlit = spot === undefined ? undefined : spotOf(graph, spot, run)
  const across = acrossOf(spot)
  const camera = useCamera(stage, graph, {
    aim: activePath(run) ?? panel,
    fitted: !open,
    spotlit,
    across,
  })
  return {
    graph,
    camera,
    journey: spotlit === undefined ? undefined : journeyOf(props, spotlit, graph),
  }
}

const stageClass = ({ journey, camera }: Picture): string =>
  classOf({
    'is-journey': journey !== undefined,
    'is-whole': journey !== undefined && journey.spotlit.rect === undefined,
    'is-dragging': camera.dragging,
    'has-off-stage': camera.offStage,
  })

const dotOf = (props: StageProps, { graph, journey, camera }: Picture): ReactNode =>
  journey === undefined || props.reel === undefined ? null : (
    <BaoWalker
      graph={graph}
      reel={props.reel}
      camera={camera.frame.scale}
      tone={WAITING.has(props.spot?.kind ?? '') ? 'attention' : 'water'}
      playing={props.playing ?? false}
    />
  )

export const Stage = (props: StageProps): ReactElement => {
  const stage = useRef<HTMLElement>(null)
  const picture = usePicture(props, stage)
  const { frame, offStage, moves } = picture.camera
  return (
    <section
      className={stageClass(picture)}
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
          graph={picture.graph}
          run={props.run}
          live={props.live}
          onOpen={props.onOpen}
          onExpand={props.onExpand}
          panel={props.panel}
          sentences={props.sentences}
          journey={picture.journey}
        >
          {dotOf(props, picture)}
        </Diagram>
      </CameraView>
      {offStage ? <StageHint /> : null}
    </section>
  )
}
