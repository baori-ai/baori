import type { ReactElement } from 'react'

import type { GraphNode } from '../../../diagram/plan-graph.js'
import { ruleWords } from '../../../state/parts/rule-chips.js'
import { Icon } from '../../player/Icon.js'

export interface RuleChipsProps {
  readonly node: GraphNode
  readonly number: number
}

/** Room under a step for its rule words. */
const UNDER = 40

/** The number badge's size, set on the step's top left corner. */
const BADGE = 26

/** A step's number on its corner and, under it, its rules as an icon and a word each. */
export const RuleChips = ({ node, number }: RuleChipsProps): ReactElement | null => {
  if (node.step === undefined) return null
  const words = ruleWords(node.step)
  return (
    <g className="journey-marks" data-marks={node.path}>
      <foreignObject x={node.x - BADGE / 2} y={node.y - BADGE / 2} width={BADGE} height={BADGE}>
        <span className="journey-number" data-step-number={number}>
          <span className="sr-only">Step </span>
          {number}
        </span>
      </foreignObject>
      {words.length === 0 ? null : (
        <foreignObject x={node.x} y={node.y + node.height + 4} width={node.width} height={UNDER}>
          <ul className="journey-rules" aria-label={`Rules of step ${String(number)}`}>
            {words.map(({ icon, word }) => (
              <li key={word} className="journey-rule" data-rule-word={word}>
                <Icon name={icon} className="journey-rule-icon" />
                {word}
              </li>
            ))}
          </ul>
        </foreignObject>
      )}
    </g>
  )
}
