import type { ReactElement } from 'react'
import type { Control } from '@baori/contract'

import { cardRows, moveName, offered } from '../../../state/controls/controls.js'
import { Icon } from '../../player/Icon.js'
import { keep, type ControlPartProps } from '../buttons.js'

export interface ControlCardProps extends ControlPartProps {
  readonly move: Exclude<Control, 'none'>
  readonly what: string
}

const ICONS = { pause: 'pause', stop: 'square', emergencyStop: 'octagon' } as const

/**
 * One control card: what it does in a plain sentence, its B7 cells for new runs, running work and waiting runs,
 * and its button, offered only when the control in force allows it. Stop and Emergency stop ask first.
 */
export const ControlCard = ({ move, what, model, buttons }: ControlCardProps): ReactElement => {
  const on = offered(model.read, move)
  const danger = move === 'emergencyStop'
  return (
    <section
      className={danger ? 'page-box control-card is-danger' : 'page-box control-card'}
      aria-label={moveName(move)}
      data-control-card={move}
    >
      <Icon name={ICONS[move]} className="control-icon" />
      <h3>{moveName(move)}</h3>
      <p className="quiet-line">{what}</p>
      <dl className="control-cells">
        {cardRows(move, model.read?.table).map(({ name, cell }) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd>{cell}</dd>
          </div>
        ))}
      </dl>
      <button
        type="button"
        className={danger ? 'action control-danger' : 'action'}
        data-control={on ? move : undefined}
        data-control-off={on ? undefined : move}
        disabled={!on || model.busy !== undefined}
        ref={keep(buttons, move)}
        onClick={() => {
          model.press(move)
        }}
      >
        {model.busy === move ? 'Applying' : moveName(move)}
      </button>
    </section>
  )
}
