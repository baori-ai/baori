import type { ReactElement } from 'react'

import { THEME_CHOICES, type ThemeChoice } from '../../state/look/look.js'
import { Icon } from '../player/Icon.js'
import { Choice } from '../shell/Choice.js'
import { THEME_WORDS } from '../shell/theme-words.js'
import { ThemePreview } from './ThemePreview.js'

export interface ThemeCardsProps {
  readonly labelledBy: string
  readonly value: ThemeChoice
  readonly onPick: (theme: ThemeChoice) => void
}

/** The three theme cards of Settings, one radio group: each card shows its theme and a check once chosen. */
export const ThemeCards = ({ labelledBy, value, onPick }: ThemeCardsProps): ReactElement => (
  <Choice
    labelledBy={labelledBy}
    name="theme"
    className="themes"
    value={value}
    onPick={onPick}
    options={THEME_CHOICES.map((theme) => ({
      value: theme,
      label: (
        <>
          <ThemePreview theme={theme} />
          <span className="theme-name">
            {THEME_WORDS[theme]}
            <span className="theme-tick">
              <Icon name="check" className="tick-icon" />
            </span>
          </span>
        </>
      ),
    }))}
  />
)
