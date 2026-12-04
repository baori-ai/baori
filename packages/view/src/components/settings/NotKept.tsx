import type { ReactElement } from 'react'

import { Icon } from '../player/Icon.js'

/** Said quietly when the browser will not keep choices: they still apply, for this visit only. */
export const NotKept = (): ReactElement => (
  <p className="settings-lost" role="status" data-settings="not-kept">
    <Icon name="info" className="quiet-icon" />
    <b>Not kept.</b> This browser is not keeping choices, so they last for this visit only.
  </p>
)
