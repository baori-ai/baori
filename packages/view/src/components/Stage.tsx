import { useEffect, useRef, type ReactElement } from 'react'

import type { Sentences } from '../diagram/explain.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { useFit } from '../hooks/use-fit.js'
import type { RunState } from '../state/run-state.js'
import { activePath } from '../state/selectors.js'
import { defined } from './defined.js'
import { Diagram } from './diagram/Diagram.js'

export interface StageProps {
  readonly graph: PlanGraph
  readonly run: RunState
  readonly live: boolean
  readonly panel?: string
  readonly sentences?: Sentences
  readonly onOpen: (path: string) => void
  readonly onExpand: (path: string) => void
}

export const Stage = ({
  graph,
  run,
  live,
  panel,
  sentences,
  onOpen,
  onExpand,
}: StageProps): ReactElement => {
  const stage = useRef<HTMLElement>(null)
  const scale = useFit(stage, graph.width)
  const active = activePath(run)
  useEffect(() => {
    if (active === undefined) return
    const found = stage.current?.querySelector(`[data-step="${CSS.escape(active)}"]`)
    found?.scrollIntoView({ inline: 'center', block: 'nearest' })
  }, [active])
  return (
    <section className="stage" ref={stage} aria-label="Diagram">
      <Diagram
        graph={graph}
        run={run}
        live={live}
        scale={scale}
        onOpen={onOpen}
        onExpand={onExpand}
        {...defined('panel', panel)}
        {...defined('sentences', sentences)}
      />
    </section>
  )
}
