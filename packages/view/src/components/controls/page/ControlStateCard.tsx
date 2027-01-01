import type { ReactElement } from 'react'

import { guardStateWords, moveName, stateCard } from '../../../state/controls/controls.js'
import { Icon } from '../../player/Icon.js'
import { keep, type ControlPartProps } from '../buttons.js'

/** The state card: everything normal, or the control in force with who, when, the reason and its undo. */
export const ControlStateCard = ({ model, buttons }: ControlPartProps): ReactElement => {
  const card = stateCard(model.read, model.last)
  const { undo } = card
  return (
    <section
      className="page-box control-state"
      aria-label="What is in force"
      data-control-state={card.state}
    >
      <Icon name={guardStateWords(model.read).icon} className="control-icon" />
      <div>
        <h2>{card.title}</h2>
        {card.lines.map((line) => (
          <p key={line}>{line}</p>
        ))}
      </div>
      {undo === undefined ? null : (
        <button
          type="button"
          className="action primary"
          data-control={undo}
          disabled={model.busy !== undefined}
          ref={keep(buttons, undo)}
          onClick={() => {
            model.press(undo)
          }}
        >
          {model.busy === undo ? 'Applying' : moveName(undo)}
        </button>
      )}
    </section>
  )
}
