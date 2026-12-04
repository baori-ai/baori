import type { ReactElement } from 'react'

import type { StepIcon } from '../../../diagram/journey/step-icons.js'
import { Icon } from '../../player/Icon.js'

export interface StepGlyphProps {
  readonly icon: StepIcon
}

/** A step card's kind icon in its tile; it reacts once, by its README reaction, when Bao reaches the step. */
export const StepGlyph = ({ icon }: StepGlyphProps): ReactElement => (
  <span className="journey-icon" data-react={icon.reaction} data-icon={icon.icon}>
    <Icon name={icon.icon} className="journey-icon-svg" />
  </span>
)
