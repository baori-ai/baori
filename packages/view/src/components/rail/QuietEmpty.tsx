import type { ReactElement, ReactNode } from 'react'

import { Icon } from '../player/Icon.js'

export interface QuietEmptyProps {
  /** The rail module that could not load, so a test or a style can find it. */
  readonly where: string
  readonly sentence: string
  /** The lead word, Not loaded unless the module loaded only in part. */
  readonly lead?: string | undefined
  readonly children?: ReactNode
}

/**
 * A rail module that could not load, said quietly: an icon, the words Not loaded (Partly loaded when only part came)
 * and one plain sentence, in the muted colour and never the error colour, so the rest of the page stays the focus.
 */
export const QuietEmpty = ({
  where,
  sentence,
  lead = 'Not loaded.',
  children,
}: QuietEmptyProps): ReactElement => (
  <div className="quiet-empty" role="status" data-quiet={where}>
    <p>
      <Icon name="info" className="quiet-icon" />
      <b>{lead}</b> {sentence}
    </p>
    {children}
  </div>
)
