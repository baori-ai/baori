import type { ReactElement } from 'react'

import type { ControlsModel } from '../../hooks/controls/use-controls.js'
import { bannerOf } from '../../state/controls/controls.js'
import { Notice } from '../Notice.js'

export interface ControlsProps {
  /** The one shared controls model of the page, so the sidebar and this banner read the same answer. */
  readonly model: ControlsModel
}

/** The Living view's control banner: one line saying what is in force, and a link to Controls to change it. */
export const Controls = ({ model }: ControlsProps): ReactElement => {
  const banner = bannerOf(model.read)
  return (
    <div className="controls" data-controls={model.read?.state.action ?? 'unknown'}>
      <Notice tone={banner.tone} text={banner.lines[0] ?? ''} />
      <a href="#controls" data-controls-link="yes">
        Open Controls
      </a>
    </div>
  )
}
