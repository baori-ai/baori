import type { ReactElement } from 'react'

import type { ThemeChoice } from '../../state/look/look.js'

export interface ThemePreviewProps {
  readonly theme: ThemeChoice
}

const PINS: Readonly<Record<ThemeChoice, readonly string[]>> = {
  system: ['baori-theme-light', 'baori-theme-dark'],
  light: ['baori-theme-light'],
  dark: ['baori-theme-dark'],
}

/** A small picture of a theme, drawn with the theme's own tokens: the sidebar, a title line and two lines. */
export const ThemePreview = ({ theme }: ThemePreviewProps): ReactElement => (
  <span className="theme-preview" aria-hidden="true">
    {PINS[theme].map((pin) => (
      <span key={pin} className={`theme-half ${pin}`}>
        <i />
        <span className="theme-lines">
          <b />
          <b />
          <b />
        </span>
      </span>
    ))}
  </span>
)
