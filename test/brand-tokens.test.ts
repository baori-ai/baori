import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { dataClasses } from '../packages/contract/src/index.js'
import {
  contrast,
  docDrift,
  fontProblems,
  fontUrls,
  lowContrastPairs,
  reachesOut,
  resolve,
  tokensIn,
  upperHex,
  type Theme,
} from './brand-check.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(root, path), 'utf8')
// Prettier writes a hex in small letters and the brand doc in capitals; CSS reads both the same, so the test reads
// capitals, and a value it plants is written as the doc writes it.
const TOKENS_IMPORT = "@import '@baori/tokens/tokens.css';"
const viewCss = read('packages/view/src/tokens.css')
const css = upperHex(read('packages/tokens/src/tokens.css') + viewCss.replace(TOKENS_IMPORT, ''))
const doc = read('docs/brand/baori.md')
const page = read('packages/view/public/brand.html')
const tokens = tokensIn(css)
const fromTokens = (relative: string): boolean =>
  existsSync(join(root, 'packages/view/src', relative))

const FIVE = {
  well: '#0B1418',
  sandstone: '#EDE6D9',
  water: '#19C2B8',
  marigold: '#F2A33C',
  sindoor: '#E5493D',
}
const THEMES: Theme[] = ['light', 'dark']

void test('AC-13: the brand doc and tokens.css hold the same values', () => {
  assert.deepEqual(docDrift(doc, css), [])
  assert.ok(doc.includes('Every visual value in any Baori UI comes from the tokens'))
})

void test('AC-13: a color that differs between the doc and tokens.css is reported', () => {
  const changed = css.replace('--color-water: #19C2B8', '--color-water: #19C2B9')
  assert.deepEqual(docDrift(doc, changed).length, 1)
})

void test('AC-13: a duration that differs between the doc and tokens.css is reported', () => {
  const changed = doc.replace(/^\| fast +\| 120ms +\|/m, '| fast | 130ms |')
  assert.deepEqual(docDrift(changed, css).length, 1)
})

void test('AC-13: a data class or semantic hex that differs from the doc is reported', () => {
  for (const [from, to] of [
    ['light-dark(#6B46A8, #B79CF0)', 'light-dark(#6B46A9, #B79CF0)'],
    ['light-dark(#5F5A50, #B8B0A2)', 'light-dark(#5F5A50, #B8B0A3)'],
    ['--color-surface: light-dark(#FFFFFF', '--color-surface: light-dark(#FFFFFE'],
    ['--color-muted: light-dark(#55606A, #A8B2AF)', '--color-muted: light-dark(#55606A, #A8B2B0)'],
    ['--color-stage: light-dark(#F1F4F4', '--color-stage: light-dark(#F1F4F5'],
    ['--color-attention: light-dark(#B45309', '--color-attention: light-dark(#B4530A'],
  ] as const) {
    assert.equal(docDrift(doc, css.replace(from, to)).length, 1, from)
  }
})

void test('AC-13: a doc data class that names the wrong shade is reported', () => {
  const changed = doc.replace(/^\| `internal` \| water-deep +\|/m, '| `internal` | marigold-deep |')
  assert.deepEqual(docDrift(changed, css), [
    '--color-data-internal: the doc differs from tokens.css in the light theme',
  ])
})

void test('AC-13: a duration changed with its doc row removed is still reported', () => {
  const changedCss = css.replace('--duration-fast: 120ms', '--duration-fast: 900ms')
  const changedDoc = doc.replace(/^\| fast +\| 120ms +\|\n/m, '')
  assert.deepEqual(docDrift(changedDoc, changedCss), [
    '--duration-fast: tokens.css holds it, the doc has no row',
  ])
})

void test('AC-13: a token with a hex or a scale value and no doc row is reported', () => {
  assert.equal(docDrift(doc.replace('| `--space-1` | 0.25rem |\n', ''), css).length, 1)
  assert.equal(docDrift(doc.replace(/^\| `--color-surface` .*\n/m, ''), css).length, 1)
})

void test('FR-1: the three owner durations are unchanged', () => {
  assert.equal(tokens.get('--duration-fast'), '120ms')
  assert.equal(tokens.get('--duration-normal'), '240ms')
  assert.equal(tokens.get('--duration-slow'), '480ms')
})

void test('AC-13: every font url exists with its OFL license beside it', () => {
  assert.equal(fontUrls(css).length, 3)
  assert.deepEqual(fontProblems(css, fromTokens), [])
})

void test('AC-13: a font url pointing at a missing file is reported', () => {
  const changed = css.replace('inter-latin-wght-normal', 'inter-latin-gone')
  assert.deepEqual(fontProblems(changed, fromTokens), [
    'missing font ../public/fonts/inter-latin-gone.woff2',
  ])
})

void test('AC-13: a font with no license beside it is reported', () => {
  const noLicense = (relative: string): boolean =>
    !relative.endsWith('inter-OFL.txt') && fromTokens(relative)
  assert.deepEqual(fontProblems(css, noLicense), ['missing license ../public/fonts/inter-OFL.txt'])
})

void test('AC-14: tokens.css and brand.html reach nothing off-origin and hold no script', () => {
  assert.equal(reachesOut(css), false)
  assert.equal(reachesOut(page), false)
})

void test('AC-14: an external url, an import or a script in the page is reported', () => {
  for (const planted of [
    '<link href="https://fonts.example/a.css">',
    "@import url('http://fonts.example/a.css');",
    '<script>1</script>',
    '<img src="a.png">',
    '<link rel="stylesheet" href="//cdn.example/a.css">',
    "<a href='//cdn.example/'>a</a>",
    '<img srcset="//x/a.png 1x">',
    '<img srcset="a.png 1x">',
  ]) {
    assert.equal(reachesOut(page + planted), true, planted)
  }
})

void test('AC-14: every semantic text pair reaches 4.5 to 1 in both themes', () => {
  assert.deepEqual(lowContrastPairs(css), [])
})

void test('AC-14: a semantic text pair below 4.5 to 1 is reported', () => {
  const changed = css.replace(
    '--color-muted: light-dark(#55606A',
    '--color-muted: light-dark(#A8B2AF',
  )
  assert.deepEqual(lowContrastPairs(changed), [
    'light: muted on background',
    'light: muted on surface',
  ])
})

void test('AC-14: the page takes every value from the tokens and names only real ones', () => {
  const style = /<style>([^]*)<\/style>/.exec(page)?.[1] ?? ''
  assert.doesNotMatch(style, /#[0-9a-f]{3,8}\b|\brgba?\(|\bhsla?\(|\d+ms\b/i)
  for (const [, name = ''] of page.matchAll(/var\((--[a-z0-9-]+)\)/g)) {
    assert.ok(tokens.has(name), name)
  }
  const defined = new Set([...tokens.values(), ...css.matchAll(/#[0-9A-F]{6}/g)].flat())
  for (const [hex = ''] of page.matchAll(/#[0-9A-Fa-f]{6}\b/g)) {
    assert.ok(defined.has(upperHex(hex)), hex)
  }
})

void test('AC-22: the five exact hexes are unchanged', () => {
  for (const [name, hex] of Object.entries(FIVE)) assert.equal(tokens.get(`--color-${name}`), hex)
})

void test('AC-22: the three darker shades reach 4.5 to 1 on sandstone', () => {
  for (const shade of ['water', 'marigold', 'sindoor']) {
    const hex = tokens.get(`--color-${shade}-deep`) ?? ''
    assert.ok(contrast(hex, FIVE.sandstone) >= 4.5, shade)
  }
})

void test('AC-22: each theme has a focus color at 3 to 1 or more on its canvas', () => {
  for (const theme of THEMES) {
    const canvas = resolve(tokens, '--color-background', theme)
    assert.ok(contrast(resolve(tokens, '--color-focus', theme), canvas) >= 3, theme)
  }
  assert.ok(contrast(FIVE.water, FIVE.sandstone) < 3)
})

void test('AC-22: the dark theme uses the exact colors for words and controls', () => {
  assert.equal(resolve(tokens, '--color-accent', 'dark'), FIVE.water)
  assert.equal(resolve(tokens, '--color-attention', 'dark'), FIVE.marigold)
  assert.equal(resolve(tokens, '--color-danger', 'dark'), tokens.get('--color-sindoor-bright'))
})

void test('FR-10: the data class tokens are the names the contract exports', () => {
  const names = [...tokens.keys()]
    .filter((name) => name.startsWith('--color-data-'))
    .map((name) => name.replace('--color-data-', ''))
  assert.deepEqual(names, [...dataClasses])
})

const hueOf = (hex: string): number => {
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map((at) => Number.parseInt(hex.slice(at, at + 2), 16))
  const max = Math.max(r, g, b)
  const span = max - Math.min(r, g, b)
  if (max === r) return (((g - b) / span) * 60 + 360) % 360
  if (max === g) return ((b - r) / span) * 60 + 120
  return ((r - g) / span) * 60 + 240
}

void test('FR-8: data classes differ from each other and danger, and secret is not red', () => {
  for (const theme of THEMES) {
    const hexes = dataClasses.map((name) => resolve(tokens, `--color-data-${name}`, theme))
    const danger = resolve(tokens, '--color-danger', theme)
    assert.equal(new Set([...hexes, danger]).size, hexes.length + 1, theme)
    const secret = hueOf(resolve(tokens, '--color-data-secret', theme))
    assert.ok(secret > 30 && secret < 330, `${theme} secret hue ${String(secret)}`)
  }
})

void test('FR-9: the untrusted marker keeps the danger color and differs by shape and word', () => {
  assert.equal(tokens.get('--color-untrusted'), 'var(--color-danger)')
  assert.notEqual(tokens.get('--mark-untrusted-border'), tokens.get('--mark-danger-border'))
  assert.ok(page.includes('>untrusted</li>') && page.includes('>danger</li>'))
})

void test('FR-16: each semantic color is written once with no second theme block', () => {
  assert.doesNotMatch(css, /@media/)
  assert.match(css, /color-scheme: light dark/)
  assert.match(page, /#light \{\s*color-scheme: light;\s*\}/)
  assert.match(page, /#dark \{\s*color-scheme: dark;\s*\}/)
})

void test('FR-17: the page links tokens.css and the font urls are relative to that file', () => {
  assert.match(page, /href="\.\.\/src\/tokens\.css"/)
  for (const url of fontUrls(css)) assert.match(url, /^\.\.\/public\/fonts\//)
})

void test('FR-20: the motion samples use token durations and honour reduced motion', () => {
  for (const name of ['fast', 'normal', 'slow']) {
    assert.match(page, new RegExp(`transition-duration: var\\(--duration-${name}\\)`))
    assert.match(page, new RegExp(`${name} ${tokens.get(`--duration-${name}`) ?? ''}`))
  }
  assert.match(page, /transition-property: transform, opacity;/)
  assert.match(page, /@media \(prefers-reduced-motion: reduce\)/)
})

void test('FR-3: the doc names both data classes outside the palette and the two inside it', () => {
  assert.match(doc, /Two data classes hold their own hexes outside the palette/)
  assert.match(doc, /`public` is a warm grey near sandstone's hue, not a mix of palette colors/)
  assert.match(doc, /`secret` is a purple with no palette hue/)
  assert.match(doc, /`internal` and `personal` use water and marigold/)
  assert.doesNotMatch(doc, /the one data class color outside the palette/)
})

void test('AC-11: --duration-travel, --duration-rest and the untrusted ring sit in tokens.css and the brand doc', () => {
  assert.equal(tokens.get('--duration-travel'), '900ms')
  assert.equal(tokens.get('--duration-rest'), '2500ms')
  assert.match(doc, /^\| travel +\| 900ms +\|/m)
  assert.match(doc, /^\| rest +\| 2500ms +\|/m)
  assert.deepEqual(docDrift(doc, css), [])
  assert.equal(tokens.get('--drop-ring-untrusted'), '2.2')
  assert.match(doc, /^\| `--drop-ring-untrusted` +\| 2\.2 +\|/m)
})

void test('the camera and the journey surfaces sit in tokens.css and the brand doc', () => {
  assert.equal(tokens.get('--duration-camera'), '900ms')
  assert.equal(tokens.get('--ease-drop'), 'cubic-bezier(0.45, 0, 0.2, 1)')
  assert.match(doc, /^\| camera +\| 900ms +\|/m)
  for (const [name, light, dark] of [
    ['--color-background', '#F7F9F9', FIVE.well],
    ['--color-surface-raised', '#FFFFFF', '#13232A'],
    ['--color-stage', '#F1F4F4', '#08100F'],
    ['--color-line', '#DCE2E3', '#27383F'],
    ['--color-attention', '#B45309', FIVE.marigold],
  ] as const) {
    assert.equal(resolve(tokens, name, 'light'), light, name)
    assert.equal(resolve(tokens, name, 'dark'), dark, name)
  }
  assert.match(tokens.get('--shadow-raised') ?? '', /^0 1px 2px light-dark/)
  assert.match(tokens.get('--shadow-lifted') ?? '', /^0 2px 4px light-dark/)
})

void test('AC-10: the Filling Dot tokens sit in tokens.css and the brand doc', () => {
  const dot = {
    '--drop-core': '14px',
    '--drop-counter-scale': '0.65',
    '--drop-min-onscreen': '17',
    '--drop-rest': '21',
    '--duration-breath': '1800ms',
    '--duration-pour': '420ms',
  }
  for (const [name, value] of Object.entries(dot)) assert.equal(tokens.get(name), value, name)
  assert.match(doc, /^\| `--drop-slosh` +\| 9 +\|/m)
  assert.deepEqual(docDrift(doc, css), [])
})

void test('AC-10: the waiting ring, the stamp and the landing easing sit in tokens.css and the brand doc', () => {
  assert.equal(tokens.get('--drop-ring-wait'), '2')
  assert.equal(tokens.get('--duration-wait-breathe'), '2400ms')
  assert.equal(tokens.get('--duration-wait-close'), '240ms')
  assert.equal(tokens.get('--duration-stamp'), '420ms')
  assert.equal(tokens.get('--duration-fill'), '2400ms')
  assert.equal(tokens.get('--ease-land'), 'cubic-bezier(0.3, 1.4, 0.5, 1)')
  assert.deepEqual(docDrift(doc, css), [])
})

void test('presenter mode: --duration-idle and --color-letterbox sit in tokens.css and the brand doc', () => {
  assert.equal(tokens.get('--duration-idle'), '2000ms')
  assert.equal(tokens.get('--color-letterbox'), '#000000')
  assert.match(doc, /^\| `--duration-idle` +\| 2000ms +\|/m)
  assert.match(doc, /^\| `--color-letterbox` +\| #000000 +\|/m)
  assert.deepEqual(docDrift(doc, css), [])
})

// @obligation AC-50
void test('AC-50: packages/view imports the tokens from @baori/tokens and holds no copy of its own', () => {
  assert.ok(viewCss.startsWith(`${TOKENS_IMPORT}\n`))
  assert.equal(tokensIn(viewCss).size, 0)
  const manifest = JSON.parse(read('packages/view/package.json')) as {
    dependencies: Record<string, string>
  }
  assert.equal(manifest.dependencies['@baori/tokens'], '*')
  assert.match(page, /href="\.\.\/\.\.\/tokens\/src\/tokens\.css"/)
})
