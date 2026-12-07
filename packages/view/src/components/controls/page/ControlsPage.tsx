import { useEffect, useState, type ReactElement } from 'react'

import type { ControlsModel } from '../../../hooks/controls/use-controls.js'
import type { AppModel } from '../../../hooks/use-app.js'
import { CONTROL_CARDS } from '../../../state/controls/controls.js'
import { AccessKey } from './AccessKey.js'
import type { Buttons } from '../buttons.js'
import { ControlCard } from './ControlCard.js'
import { ControlPrompts } from '../ControlPrompts.js'
import { ControlStateCard } from './ControlStateCard.js'
import { HeldRuns } from './HeldRuns.js'
import { StuckList } from './StuckList.js'

export interface ControlsPageProps {
  /** The one shared controls model, so the sidebar footer changes in the same view after a control. */
  readonly controls: ControlsModel
  readonly keyModel: AppModel['key']
}

/** Controls: what is in force, the three controls, held runs, what is stuck, and the access key. */
export const ControlsPage = ({ controls, keyModel }: ControlsPageProps): ReactElement => {
  const [buttons] = useState<Buttons>(() => new Map())
  useEffect(() => controls.drop, [controls.drop])
  return (
    <main
      className="page controls-page"
      data-page="controls"
      data-controls-page={controls.read?.state.action ?? 'unknown'}
    >
      <header className="page-head">
        <h1 tabIndex={-1} data-page-title="controls">
          Controls
        </h1>
        <p className="lede">
          One place to pause or stop every agent, see what is stuck, and set the key this console
          uses.
        </p>
      </header>
      <ControlStateCard model={controls} buttons={buttons} />
      {controls.refusal === undefined ? null : (
        <p className="said control-refusal" role="alert" data-control-refusal="yes">
          {controls.refusal}
        </p>
      )}
      <HeldRuns model={controls} buttons={buttons} />
      <p className="eyebrow">If something looks wrong</p>
      <div className="control-cards">
        {CONTROL_CARDS.map(({ move, what }) => (
          <ControlCard key={move} move={move} what={what} model={controls} buttons={buttons} />
        ))}
      </div>
      <ControlPrompts model={controls} buttons={buttons} />
      <div className="controls-two">
        <StuckList />
        <AccessKey keyModel={keyModel} />
      </div>
    </main>
  )
}
