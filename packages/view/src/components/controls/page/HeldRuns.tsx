import type { ReactElement } from 'react'

import { offersRelease } from '../../../state/controls/controls.js'
import { keep, type ControlPartProps } from '../buttons.js'

/** The runs Emergency stop held, once it is undone: a button opens the screen to release or cancel each. */
export const HeldRuns = ({ model, buttons }: ControlPartProps): ReactElement | null =>
  offersRelease(model.read) ? (
    <section className="page-box" aria-label="Runs held by the emergency stop" data-held="yes">
      <p className="quiet-line">
        {`${String(model.read?.heldRuns?.length ?? 0)} held by the emergency stop. Release a run to let it carry on, or cancel it.`}
      </p>
      <button
        type="button"
        className="action"
        data-control="release"
        disabled={model.busy !== undefined}
        ref={keep(buttons, 'release')}
        onClick={() => {
          model.openRelease(true)
        }}
      >
        Held runs
      </button>
    </section>
  ) : null
