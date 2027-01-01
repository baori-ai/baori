import type { ReactElement } from 'react'

import type { ControlsModel } from '../../hooks/controls/use-controls.js'
import { capacityLines, lastKnownLines } from '../../state/controls/capacity.js'
import { bannerOf } from '../../state/controls/controls.js'
import { Notice } from '../Notice.js'

export interface ControlsProps {
  /** The one shared controls model of the page, so the sidebar and this banner read the same answer. */
  readonly model: ControlsModel
}

/**
 * The Living view's control banner: one line saying what is in force, and a link to Controls to change it. With no
 * control in force it is left out, as the sidebar footer already says all agents are running.
 */
export const Controls = ({ model }: ControlsProps): ReactElement | null => {
  if (model.read?.state.action === 'none') return null
  const banner = bannerOf(model.read, model.last)
  const { read, last } = model
  const more = read === undefined ? lastKnownLines(last) : capacityLines(read)
  return (
    <div className="controls" data-controls={model.read?.state.action ?? 'unknown'}>
      <Notice tone={banner.tone} text={[banner.lines[0] ?? '', ...more].join(' ')} />
      <a href="#controls" className="action" data-controls-link="yes">
        Open Controls
      </a>
    </div>
  )
}
