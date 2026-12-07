import assert from 'node:assert/strict'
import { test } from 'node:test'

import { MOTION_KEY, THEME_KEY } from '../src/state/look/look.js'
import {
  allKept,
  PREFERENCE_KEYS,
  PERSONALITY_KEY,
  prefsIn,
  readPersonality,
  readTechnical,
  TECHNICAL_KEY,
  writeTechnical,
} from '../src/state/look/prefs.js'
import { storedPref } from '../src/state/look/stored.js'
import { SETTINGS_KEY } from '../src/state/story/player/settings.js'

/** A stand-in storage, optionally refusing reads or writes as a blocked browser does. */
const storageOf = (
  entries: Map<string, string> = new Map(),
  refuse: { readonly read?: boolean; readonly write?: boolean } = {},
) => ({
  entries,
  getItem: (key: string): string | null => {
    if (refuse.read === true) throw new Error('SecurityError')
    return entries.get(key) ?? null
  },
  setItem: (key: string, value: string): void => {
    if (refuse.write === true) throw new Error('QuotaExceededError')
    entries.set(key, value)
  },
})

type Heard = (event: { readonly key: string | null; readonly newValue: string | null }) => void

/** A stand-in page that lets a test play another tab's storage event. */
const pageOf = () => {
  const heard: Heard[] = []
  return {
    heard,
    addEventListener: (type: string, listener: Heard) => {
      if (type === 'storage') heard.push(listener)
    },
  } as unknown as Pick<Window, 'addEventListener'> & { readonly heard: Heard[] }
}

void test('FR-9 INV-1 AC-68: the view keeps only the baori.view preference keys, Bao’s personality among them', () => {
  assert.deepEqual(PREFERENCE_KEYS, [
    'baori.view.theme',
    'baori.view.motion',
    'baori.view.player',
    'baori.view.technical',
    'baori.view.personality',
  ])
  const storage = storageOf()
  const prefs = prefsIn({ storage: () => storage })
  prefs.theme.set('dark')
  prefs.motion.set('reduced')
  prefs.player.set({ speed: 2, real: true })
  prefs.technical.set(true)
  prefs.personality.set(false)
  assert.equal(storage.entries.get(PERSONALITY_KEY), 'off')
  assert.deepEqual([...storage.entries.keys()].sort(), [...PREFERENCE_KEYS].sort())
})

void test('AC-19 FR-21: values today’s player bar and Technical switch stored are read unchanged', () => {
  const storage = storageOf(
    new Map([
      [SETTINGS_KEY, '{"speed":0.5,"real":true}'],
      [TECHNICAL_KEY, 'on'],
      [THEME_KEY, 'light'],
      [MOTION_KEY, 'full'],
    ]),
  )
  const prefs = prefsIn({ storage: () => storage })
  assert.deepEqual(prefs.player.get(), { speed: 0.5, real: true })
  assert.equal(prefs.technical.get(), true)
  assert.equal(prefs.theme.get(), 'light')
  assert.equal(prefs.motion.get(), 'full')
  assert.equal(allKept(prefs), true)
})

void test('AC-19 AC-20: a change on one side is heard by every listener of the same preference', () => {
  const storage = storageOf()
  const prefs = prefsIn({ storage: () => storage })
  let told = 0
  const stop = prefs.technical.subscribe(() => {
    told += 1
  })
  assert.equal(prefs.technical.set(true), true)
  assert.equal(storage.entries.get(TECHNICAL_KEY), 'on')
  assert.equal(prefs.technical.get(), true)
  prefs.technical.set(false)
  assert.equal(storage.entries.get(TECHNICAL_KEY), 'off')
  stop()
  prefs.technical.set(true)
  assert.equal(told, 2)
})

void test('AC-4 AC-21 FR-22: blocked storage still applies every choice for the visit and says it is not kept', () => {
  const prefs = prefsIn({ storage: () => storageOf(new Map(), { read: true, write: true }) })
  assert.equal(prefs.theme.get(), 'system')
  assert.equal(allKept(prefs), false)
  assert.equal(prefs.theme.set('dark'), false)
  assert.equal(prefs.theme.get(), 'dark')
  assert.equal(prefs.player.set({ speed: 2, real: false }), false)
  assert.deepEqual(prefs.player.get(), { speed: 2, real: false })
})

void test('AC-21: a write that fails after a good read marks only that preference as not kept', () => {
  const prefs = prefsIn({ storage: () => storageOf(new Map(), { write: true }) })
  assert.equal(allKept(prefs), true)
  assert.equal(prefs.motion.set('reduced'), false)
  assert.equal(prefs.motion.kept(), false)
  assert.equal(prefs.theme.kept(), true)
  assert.equal(allKept(prefs), false)
})

void test('AC-5: another tab’s write is checked against the list before it shows', () => {
  const page = pageOf()
  const pref = storedPref(
    { key: THEME_KEY, read: (raw) => (raw === 'dark' ? 'dark' : 'system'), write: String },
    { storage: () => storageOf(), heard: page },
  )
  let told = 0
  pref.subscribe(() => {
    told += 1
  })
  for (const listener of page.heard) listener({ key: THEME_KEY, newValue: 'dark' })
  assert.equal(pref.get(), 'dark')
  for (const listener of page.heard) listener({ key: THEME_KEY, newValue: '<script>' })
  assert.equal(pref.get(), 'system')
  for (const listener of page.heard) listener({ key: 'other.key', newValue: 'dark' })
  assert.equal(pref.get(), 'system')
  assert.equal(told, 2)
})

void test('FR-21: the Technical words are on and off, and anything else reads as off', () => {
  assert.equal(readTechnical('on'), true)
  assert.equal(readTechnical('off'), false)
  assert.equal(readTechnical(null), false)
  assert.equal(writeTechnical(true), 'on')
  assert.equal(writeTechnical(false), 'off')
})

void test('AC-68: Bao’s personality is on by default, and only exactly off turns it off', () => {
  assert.equal(readPersonality('off'), false)
  assert.equal(readPersonality('on'), true)
  assert.equal(readPersonality(null), true)
  for (const odd of ['OFF', 'Off', ' off', 'false', '0', ''])
    assert.equal(readPersonality(odd), true, odd)
  const storage = storageOf(new Map([[PERSONALITY_KEY, 'off']]))
  assert.equal(prefsIn({ storage: () => storage }).personality.get(), false)
  const odd = storageOf(new Map([[PERSONALITY_KEY, 'nope']]))
  assert.equal(prefsIn({ storage: () => odd }).personality.get(), true)
})
