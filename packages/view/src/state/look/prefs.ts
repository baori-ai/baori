import {
  readSettings,
  SETTINGS_KEY,
  writeSettings,
  type PlayerSettings,
} from '../story/player/settings.js'
import {
  MOTION_KEY,
  readMotion,
  readTheme,
  THEME_KEY,
  type MotionChoice,
  type ThemeChoice,
} from './look.js'
import { storedPref, type PrefPlace, type StoredPref } from './stored.js'

export const TECHNICAL_KEY = 'baori.view.technical'

/** The only keys this view keeps in browser storage: appearance and playback, never a key, a token or run data. */
export const PREFERENCE_KEYS = [THEME_KEY, MOTION_KEY, SETTINGS_KEY, TECHNICAL_KEY] as const

export const readTechnical = (raw: string | null): boolean => raw === 'on'

export const writeTechnical = (on: boolean): string => (on ? 'on' : 'off')

export interface Prefs {
  readonly theme: StoredPref<ThemeChoice>
  readonly motion: StoredPref<MotionChoice>
  readonly player: StoredPref<PlayerSettings>
  readonly technical: StoredPref<boolean>
}

const same = (value: string): string => value

/** The four preferences of one page, each read once from storage and then shared. */
export const prefsIn = (place: PrefPlace): Prefs => ({
  theme: storedPref({ key: THEME_KEY, read: readTheme, write: same }, place),
  motion: storedPref({ key: MOTION_KEY, read: readMotion, write: same }, place),
  player: storedPref({ key: SETTINGS_KEY, read: readSettings, write: writeSettings }, place),
  technical: storedPref({ key: TECHNICAL_KEY, read: readTechnical, write: writeTechnical }, place),
})

/** Whether every preference this visit touched is kept by the browser. */
export const allKept = (prefs: Prefs): boolean =>
  Object.values(prefs).every((pref: StoredPref<unknown>) => pref.kept())
