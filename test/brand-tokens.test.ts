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
  KIT,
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
const css = upperHex(
  read('packages/tokens/src/tokens.css') +
    viewCss.replace(/@import '@baori\/tokens\/[^']+';\n?/g, ''),
)
const doc = read('docs/brand/baori.md')
const page = read('packages/view/public/brand.html')
const tokens = tokensIn(css)
const fromTokens = (relative: string): boolean =>
  existsSync(join(root, 'packages/view/src', relative))

const GONE = ['well', 'sandstone', 'water', 'marigold', 'sindoor']
const THEMES: Theme[] = ['light', 'dark']

void test('AC-13 AC-1: the brand doc and tokens.css hold the same values', () => {
  assert.deepEqual(docDrift(doc, css), [])
  assert.ok(doc.includes('Every visual value in any Baori UI comes from the tokens'))
})

void test('AC-1: tokens.css holds the developer kit 1.0 values in both themes and the doc names the kit as its source', () => {
  for (const [name, light, dark] of KIT) {
    assert.equal(resolve(tokens, name, 'light'), light, name)
    assert.equal(resolve(tokens, name, 'dark'), dark, name)
  }
  assert.match(doc, /The source of the brand is \*\*Baori developer kit 1\.0\*\*/)
  for (const name of GONE) assert.equal(tokens.has(`--color-${name}`), false, name)
})

void test('AC-13: a color that differs between the doc and tokens.css is reported', () => {
  const changed = css.replace(
    '--color-line: light-dark(#D9E3E5',
    '--color-line: light-dark(#D9E3E6',
  )
  assert.deepEqual(docDrift(doc, changed).length, 1)
})

void test('AC-13: a duration that differs between the doc and tokens.css is reported', () => {
  const changed = doc.replace(/^\| fast +\| 120ms +\|/m, '| fast | 130ms |')
  assert.deepEqual(docDrift(changed, css).length, 1)
})

void test('AC-13: a data class or semantic hex that differs from the doc is reported', () => {
  for (const [from, to] of [
    ['light-dark(#D3EAEA, #1E4A52)', 'light-dark(#D3EAEB, #1E4A52)'],
    ['light-dark(#EDF3F3, #182E35)', 'light-dark(#EDF3F3, #182E36)'],
    ['--color-surface: light-dark(#FFFFFF', '--color-surface: light-dark(#FFFFFE'],
    ['--color-muted: light-dark(#536870, #A2B6BF)', '--color-muted: light-dark(#536870, #A2B6C0)'],
    ['--color-surface-2: light-dark(#F0F5F5', '--color-surface-2: light-dark(#F0F5F6'],
    ['--color-attention: light-dark(#845113', '--color-attention: light-dark(#845114'],
  ] as const) {
    assert.equal(docDrift(doc, css.replace(from, to)).length, 1, from)
  }
})

void test('AC-13: a doc data class that names the wrong shade is reported', () => {
  const changed = doc.replace(
    /^\| `--color-data-internal` \| #E3F1F1 +\|/m,
    '| `--color-data-internal` | #D3EAEA |',
  )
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

void test('AC-13 AC-30: the two Plus Jakarta Sans files exist with their OFL license beside them', () => {
  assert.deepEqual(fontUrls(css), [
    '../public/fonts/jakarta-body.ttf',
    '../public/fonts/jakarta-semibold.ttf',
  ])
  assert.doesNotMatch(css, /Space Grotesk|'Inter'|JetBrains Mono/)
  assert.deepEqual(fontProblems(css, fromTokens), [])
})

void test('AC-13: a font url pointing at a missing file is reported', () => {
  const changed = css.replace('jakarta-body.ttf', 'jakarta-gone.ttf')
  assert.deepEqual(fontProblems(changed, fromTokens), [
    'missing font ../public/fonts/jakarta-gone.ttf',
  ])
})

void test('AC-13: a font with no license beside it is reported', () => {
  const noLicense = (relative: string): boolean =>
    !relative.endsWith('plusjakartasans-ofl.txt') && fromTokens(relative)
  assert.deepEqual(fontProblems(css, noLicense), [
    'missing license ../public/fonts/plusjakartasans-ofl.txt',
    'missing license ../public/fonts/plusjakartasans-ofl.txt',
  ])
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

void test('AC-14 AC-1: every semantic text pair reaches 4.5 to 1 in both themes', () => {
  assert.deepEqual(lowContrastPairs(css), [])
})

void test('AC-14: a semantic text pair below 4.5 to 1 is reported', () => {
  const changed = css.replace(
    '--color-muted: light-dark(#536870',
    '--color-muted: light-dark(#A2B6BF',
  )
  assert.deepEqual(lowContrastPairs(changed), [
    'light: muted on background',
    'light: muted on surface',
    'light: muted on surface-2',
    'light: muted on selected',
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

void test('AC-1: each theme has a focus color and a control border at 3 to 1 or more on its canvas', () => {
  for (const theme of THEMES) {
    for (const canvas of ['--color-background', '--color-surface']) {
      const ground = resolve(tokens, canvas, theme)
      for (const mark of ['--color-focus', '--color-control', '--color-untrusted']) {
        assert.ok(contrast(resolve(tokens, mark, theme), ground) >= 3, `${theme} ${mark}`)
      }
    }
  }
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

void test('AC-28 FR-8: data classes are teal tints that differ from each other and danger, with no purple', () => {
  for (const theme of THEMES) {
    const hexes = dataClasses.map((name) => resolve(tokens, `--color-data-${name}`, theme))
    const danger = resolve(tokens, '--color-danger', theme)
    assert.equal(new Set([...hexes, danger]).size, hexes.length + 1, theme)
    for (const hex of hexes) {
      const hue = hueOf(hex)
      assert.ok(hue >= 160 && hue <= 200, `${theme} ${hex} hue ${String(hue)}`)
      assert.ok(contrast(resolve(tokens, '--color-text', theme), hex) >= 4.5, hex)
    }
  }
  assert.match(doc, /teal tints with the class word on them, and no purple/)
})

void test('AC-29 FR-9: the untrusted marker takes the warning color, never danger, and differs by shape, mark and word', () => {
  assert.equal(tokens.get('--color-untrusted'), 'var(--color-attention)')
  assert.notEqual(tokens.get('--mark-untrusted-border'), tokens.get('--mark-danger-border'))
  assert.equal(tokens.get('--mark-untrusted-border'), 'dashed')
  const chips = [...page.matchAll(/<li class="chip m-untrusted">([\s\S]*?)<\/li>/g)].map(
    ([, chip]) => chip ?? '',
  )
  assert.equal(chips.length, 2)
  for (const chip of chips) {
    assert.match(
      chip,
      /<svg[\s\S]*class="mark-icon"[\s\S]*aria-hidden="true"[\s\S]*<\/svg>\s*Untrusted\s*$/,
    )
  }
  assert.ok(page.includes('>danger</li>'))
  assert.match(
    doc,
    /dashed border, an alert mark and the word Untrusted, all in the warning color and never red/,
  )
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
    ['--color-background', '#FCFDFD', '#0C171C'],
    ['--color-surface-raised', '#FFFFFF', '#112128'],
    ['--color-stage', '#F0F5F5', '#152930'],
    ['--color-line', '#D9E3E5', '#2C424C'],
    ['--color-attention', '#845113', '#E6C08D'],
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
    '--drop-min-onscreen': '30',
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
