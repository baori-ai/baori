import { useState, type ReactElement } from 'react'

import type { ControlsModel } from '../../hooks/controls/use-controls.js'
import { bannerOf } from '../../state/controls/controls.js'
import { Notice } from '../Notice.js'
import { ControlButtons, type Buttons } from './ControlButtons.js'
import { ControlPrompts } from './ControlPrompts.js'

export interface ControlsProps {
  /** The one shared controls model of the page, so the sidebar and this banner read the same answer. */
  readonly model: ControlsModel
}

/** The control banner in the notices strip, the moves allowed now, their confirmation and the release screen. */
export const Controls = ({ model }: ControlsProps): ReactElement => {
  const [buttons] = useState<Buttons>(() => new Map())
  const banner = bannerOf(model.read)
  return (
    <div className="controls" data-controls={model.read?.state.action ?? 'unknown'}>
      {banner.lines.map((line) => (
        <Notice key={line} tone={banner.tone} text={line} />
      ))}
      <ControlButtons model={model} buttons={buttons} />
      {model.refusal === undefined ? null : (
        <p className="said control-refusal" role="alert" data-control-refusal="yes">
          {model.refusal}
        </p>
      )}
      <ControlPrompts model={model} buttons={buttons} />
    </div>
  )
}
