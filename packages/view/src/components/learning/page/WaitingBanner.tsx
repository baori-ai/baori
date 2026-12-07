import type { ReactElement } from 'react'

import { LEARNED_WORDS } from '../../../state/learning/learned.js'
import { Icon } from '../../player/Icon.js'

export interface WaitingBannerProps {
  /** How many lesson approvals wait, from the lists the app already polls. */
  readonly count: number
}

/** The banner when a new lesson waits for a person: it links to Needs you, where it is answered. */
export const WaitingBanner = ({ count }: WaitingBannerProps): ReactElement => (
  <a className="page-box waiting-banner" href="#needs" data-waiting-lessons={count}>
    <Icon name="lesson" className="control-icon" />
    <span>
      <strong>{LEARNED_WORDS.waiting}</strong>
      <span className="quiet-line">
        {count === 1 ? '1 lesson waits.' : `${String(count)} lessons wait.`}
      </span>
    </span>
    <span className="action primary">{LEARNED_WORDS.review}</span>
  </a>
)
