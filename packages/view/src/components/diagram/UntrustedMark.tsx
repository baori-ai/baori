import type { ReactElement } from 'react'

import { Icon } from '../player/Icon.js'

export interface UntrustedMarkProps {
  /** The part of the view the mark sits in, so a test or a style can find it. */
  readonly where: string
}

/** Text no step may obey: a dashed border, the alert mark and the word Untrusted, in the warning colour, never red. */
export const UntrustedMark = ({ where }: UntrustedMarkProps): ReactElement => (
  <span className="untrusted-mark" data-untrusted-mark={where}>
    <Icon name="alert" className="untrusted-icon" />
    Untrusted
  </span>
)
