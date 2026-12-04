import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { dataClasses, type Step } from '@baori/contract'
import { themePin } from '@baori/tokens'

import {
  applyLook,
  computerReduces,
  MOTION_CHOICES,
  MOTION_KEY,
  motionIsReduced,
  motionReduced,
  readMotion,
  readTheme,
  safeRead,
  storedLook,
  THEME_CHOICES,
  THEME_KEY,
} from '../src/state/look/look.js'
import { StepMarks } from '../src/components/diagram/node/StepMarks.js'
import { packageRoot } from './bundle-support.js'
import { render } from './draw-support.js'

/** A stand-in root element that keeps its attributes, as the page's html element does. */
const rootOf = (): Element & { readonly held: Map<string, string> } => {
  const held = new Map<string, string>()
  return {
    held,
    getAttribute: (name: string) => held.get(name) ?? null,
    setAttribute: (name: string, value: string) => {
      held.set(name, value)
    },
    removeAttribute: (name: string) => {
      held.delete(name)
    },
  } as unknown as Element & { readonly held: Map<string, string> }
}

const storageOf = (entries: Record<string, string>) => ({
  getItem: (key: string): string | null => entries[key] ?? null,
})

const blocked = {
  getItem: (): string | null => {
    throw new Error('SecurityError: storage is blocked')
  },
}

void test('AC-5 FR-4: a stored theme counts only when it is exactly system, light or dark', () => {
  assert.deepEqual(THEME_CHOICES, ['system', 'light', 'dark'])
  for (const theme of THEME_CHOICES) assert.equal(readTheme(theme), theme)
  for (const odd of [null, '', 'Dark', ' dark', 'dark ', 'x'.repeat(5000), '<img src=x>', 'neon']) {
    assert.equal(readTheme(odd), 'system', String(odd))
  }
})

void test('AC-6 FR-5: a stored movement outside the list counts as Like my computer, the default', () => {
  assert.deepEqual(MOTION_CHOICES, ['system', 'full', 'reduced'])
  for (const motion of MOTION_CHOICES) assert.equal(readMotion(motion), motion)
  for (const odd of [null, '', 'none', 'REDUCED', '<b>']) assert.equal(readMotion(odd), 'system')
})

void test('AC-8 FR-5: Like my computer follows the computer both ways, Full beats it and Reduced applies anyway', () => {
  assert.equal(motionReduced('system', true), true)
  assert.equal(motionReduced('system', false), false)
  assert.equal(motionReduced('full', true), false)
  assert.equal(motionReduced('full', false), false)
  assert.equal(motionReduced('reduced', false), true)
  assert.equal(motionReduced('reduced', true), true)
})

void test('AC-6: an unknown stored movement with a computer asking for reduced motion stays reduced', () => {
  const look = storedLook({
    read: safeRead(() => storageOf({ [MOTION_KEY]: 'sideways' })),
    reduces: () => true,
  })
  assert.deepEqual(look, { theme: 'system', reduced: true })
})

void test('AC-8: the computer reduces only where a media query answers that it does', () => {
  assert.equal(computerReduces(undefined), false)
  assert.equal(
    computerReduces(() => ({ matches: true })),
    true,
  )
  assert.equal(
    computerReduces(() => ({ matches: false })),
    false,
  )
})

void test('AC-4: blocked storage reads as nothing stored, so the view follows the computer and never throws', () => {
  const read = safeRead(() => blocked)
  assert.equal(read(THEME_KEY), null)
  assert.deepEqual(storedLook({ read, reduces: () => false }), {
    theme: 'system',
    reduced: false,
  })
  const missing = safeRead(() => {
    throw new Error('no storage at all')
  })
  assert.equal(missing(THEME_KEY), null)
})

void test('AC-2 AC-3 FR-3: Light and Dark pin data-theme through the tokens theme pin, and System removes it', () => {
  const root = rootOf()
  applyLook(root, { theme: 'dark', reduced: false })
  assert.equal(root.held.get(themePin('dark').attribute), 'dark')
  applyLook(root, { theme: 'light', reduced: false })
  assert.equal(root.held.get('data-theme'), 'light')
  applyLook(root, { theme: 'system', reduced: false })
  assert.equal(root.held.has('data-theme'), false)
})

void test('AC-5 INV-2: a hostile stored theme never reaches the root', () => {
  const root = rootOf()
  root.setAttribute('data-theme', 'dark')
  const look = storedLook({
    read: safeRead(() => storageOf({ [THEME_KEY]: '"><script>alert(1)</script>' })),
    reduces: () => false,
  })
  applyLook(root, look)
  assert.deepEqual([...root.held], [])
})

void test('AC-7 AC-9 FR-6: reduced motion is one root attribute that the script readers read back', () => {
  const root = rootOf()
  applyLook(root, { theme: 'system', reduced: true })
  assert.equal(root.held.get('data-motion'), 'reduced')
  assert.equal(motionIsReduced(root), true)
  applyLook(root, { theme: 'system', reduced: false })
  assert.equal(root.held.has('data-motion'), false)
  assert.equal(motionIsReduced(root), false)
  assert.equal(motionIsReduced(undefined), false)
})

void test('AC-32 FR-8: the pre-paint script and Settings take the keys and the allowed values from one module', () => {
  const early = readFileSync(join(packageRoot, 'src/look-early.ts'), 'utf8')
  assert.match(early, /from '\.\/state\/look\/look\.js'/)
  assert.doesNotMatch(early, /baori\.view|'light'|'dark'|'reduced'|'full'/)
  const prefs = readFileSync(join(packageRoot, 'src/state/look/prefs.ts'), 'utf8')
  assert.match(
    prefs,
    /MOTION_KEY,[^]*readMotion,[^]*readTheme,[^]*THEME_KEY,[^]*from '\.\/look\.js'/,
  )
  assert.equal(THEME_KEY, 'baori.view.theme')
  assert.equal(MOTION_KEY, 'baori.view.motion')
})

void test('AC-7 FR-6: every motion rule in the stylesheets keys off the root attribute, not the media query', () => {
  const sheets = ['approval-stage', 'diagram', 'ending', 'frames', 'journey', 'player', 'shell']
  for (const name of sheets) {
    const css = readFileSync(join(packageRoot, 'src/styles', `${name}.css`), 'utf8')
    assert.doesNotMatch(css, /prefers-reduced-motion/, name)
    assert.match(css, /:root\[data-motion='reduced'\]/, name)
  }
  const pulse = readFileSync(join(packageRoot, 'src/components/diagram/Pulse.tsx'), 'utf8')
  assert.doesNotMatch(pulse, /matchMedia/)
  assert.match(pulse, /reducedMotion\(\)/)
})

void test('AC-28 FR-25: a step reading each data class draws its teal tint behind the class word, never purple or danger', () => {
  const markup = render(StepMarks, {
    step: {
      id: 'read',
      kind: 'tool',
      title: 'Read',
      tool: 't',
      service: 's',
      access: 'read',
      dataClasses: [...dataClasses],
    } as unknown as Step,
  })
  const css = readFileSync(join(packageRoot, 'src/styles/diagram.css'), 'utf8')
  for (const name of dataClasses) {
    assert.match(markup, new RegExp(`class="chip chip-${name}">${name}</span>`))
    assert.match(
      css,
      new RegExp(`\\.chip-${name} \\{\\n  background: var\\(--color-data-${name}\\);`),
    )
  }
  assert.match(css, /\.chip \{[^}]*color: var\(--color-text\);/)
  assert.doesNotMatch(css, /\.chip-[a-z]+ \{[^}]*--color-danger/)
})
