import type { MotionChoice, ThemeChoice } from '../../state/look/look.js'

/** The words of each theme choice, the same in the sidebar and on Settings. */
export const THEME_WORDS: Readonly<Record<ThemeChoice, string>> = {
  system: 'System',
  light: 'Light',
  dark: 'Dark',
}

/** The words of each movement choice. */
export const MOTION_WORDS: Readonly<Record<MotionChoice, string>> = {
  system: 'Like my computer',
  full: 'Full',
  reduced: 'Reduced',
}
