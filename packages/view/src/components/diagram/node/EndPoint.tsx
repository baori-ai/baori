import type { ReactElement } from 'react'

import type { GraphNode } from '../../../diagram/plan-graph.js'
import { ENTRY_ICON } from '../../../diagram/journey/step-icons.js'
import { StepGlyph } from '../journey/StepGlyph.js'
import { OutputButton } from './OutputButton.js'

export interface EndPointProps {
  readonly node: GraphNode
  readonly done: boolean
  readonly onOpen: (path: string) => void
  readonly plain?: boolean
  readonly ending?: 'filled' | 'stopped' | undefined
}

const WORDS: Readonly<Record<string, string>> = {
  entry: 'entry',
  tool: 'tool',
  channel: 'channel',
}

const PLAIN: Readonly<Record<string, readonly [string, string]>> = {
  entry: ['Start', 'A ticket arrives'],
}

export const EndPoint = ({
  node,
  done,
  onOpen,
  plain = false,
  ending,
}: EndPointProps): ReactElement => (
  <foreignObject x={node.x} y={node.y} width={node.width} height={node.height}>
    {node.kind === 'output' ? (
      <OutputButton done={done} onOpen={onOpen} plain={plain} ending={ending} />
    ) : (
      <div className={`end end-${node.kind}`} data-end={node.kind}>
        {plain && node.kind === 'entry' ? <StepGlyph icon={ENTRY_ICON} /> : null}
        <span className="end-word">{plain ? PLAIN[node.kind]?.[0] : WORDS[node.kind]}</span>
        <span className="end-label">{plain ? PLAIN[node.kind]?.[1] : node.label}</span>
      </div>
    )}
  </foreignObject>
)
