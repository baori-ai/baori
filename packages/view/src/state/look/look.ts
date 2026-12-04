import { themePin } from '@baori/tokens'

/**
 * How the console looks for one person: the theme and the movement they chose, kept in this browser. The pre-paint
 * script and the Settings page both read the key names and the allowed values here, so first paint and Settings
 * never disagree.
 */

export const THEME_KEY = 'baori.view.theme'

export const MOTION_KEY = 'baori.view.motion'

export const THEME_CHOICES = ['system', 'light', 'dark'] as const

export type ThemeChoice = (typeof THEME_CHOICES)[number]

export const MOTION_CHOICES = ['system', 'full', 'reduced'] as const

export type MotionChoice = (typeof MOTION_CHOICES)[number]

/** The root attribute every motion rule and reader keys off: present only while motion is reduced. */
const MOTION_ATTRIBUTE = 'data-motion'

const MOTION_REDUCED = 'reduced'

export const REDUCE_QUERY = '(prefers-reduced-motion: reduce)'

/** A stored value counts only when it is exactly one of the list; anything else is the first, the default. */
const chosen = <T extends string>(list: readonly [T, ...T[]], raw: string | null): T =>
  list.find((value) => value === raw) ?? list[0]

export const readTheme = (raw: string | null): ThemeChoice => chosen(THEME_CHOICES, raw)

export const readMotion = (raw: string | null): MotionChoice => chosen(MOTION_CHOICES, raw)

/** Full beats the computer's request for less motion; Reduced applies even when the computer allows it. */
export const motionReduced = (choice: MotionChoice, computerReduces: boolean): boolean =>
  choice === 'reduced' || (choice === 'system' && computerReduces)

/** Whether the computer asks for less motion, false where no media query can be read. */
export const computerReduces = (
  media: ((query: string) => { readonly matches: boolean }) | undefined,
): boolean => media?.(REDUCE_QUERY).matches === true

/** One storage read that never throws: blocked storage reads as nothing stored. */
export const safeRead =
  (storage: () => Pick<Storage, 'getItem'>) =>
  (key: string): string | null => {
    try {
      return storage().getItem(key)
    } catch {
      return null
    }
  }

export interface Look {
  readonly theme: ThemeChoice
  readonly reduced: boolean
}

export interface LookSources {
  readonly read: (key: string) => string | null
  readonly reduces: () => boolean
}

/** The look stored in this browser, checked against the exact lists. */
export const storedLook = ({ read, reduces }: LookSources): Look => ({
  theme: readTheme(read(THEME_KEY)),
  reduced: motionReduced(readMotion(read(MOTION_KEY)), reduces()),
})

/** Pins Light or Dark on the root through the tokens' theme pin, and removes the pin for System. */
export const applyLook = (root: Element, { theme, reduced }: Look): void => {
  if (theme === 'system') root.removeAttribute(themePin('light').attribute)
  else root.setAttribute(themePin(theme).attribute, themePin(theme).value)
  if (reduced) root.setAttribute(MOTION_ATTRIBUTE, MOTION_REDUCED)
  else root.removeAttribute(MOTION_ATTRIBUTE)
}

/** Whether motion is reduced on this page now: the one attribute the pre-paint script and Settings set. */
export const motionIsReduced = (root: Element | undefined): boolean =>
  root?.getAttribute(MOTION_ATTRIBUTE) === MOTION_REDUCED
