import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { type Case, findingsOf, judge, root } from './rule-support/react-rule-harness.js'
import { inTemp, put } from './rule-support/rule-temp-project.js'

const PUBLIC = '../public/'
const IMPORTS = 'styling/003-imports-allowed'
const COLOR = 'styling/001-no-color-literals'
const STYLE = 'styling/002-style-prop-allowlist'
const MOTION = 'motion/001-motion-values-from-tokens'
const NETWORK = 'state/001-network-only-in-data'
const COMPONENTS = 'components/001-one-component-per-file'
const BRAND = 'packages/view/public/brand.html'

const at = (file: string, text: string): Case => [`${PUBLIC}${file}`, text]

void test('RL-2d58: a CDN under packages/view/public is a finding, a local load is not', () => {
  judge(
    IMPORTS,
    [
      at('index.html', '<link rel="stylesheet" href="https://cdn.tailwindcss.com">'),
      at('index.html', '<script src="//cdn.x/x.js"></script>'),
      at('index.html', '<style>@import url(https://cdn.x/a.css);</style>'),
      at('a.css', '@font-face{src:url(https://cdn.x/f.woff2)}'),
      at('app.js', "import x from 'lucide-react'\nexport default x"),
    ],
    [
      at('index.html', '<link rel="stylesheet" href="../src/tokens.css">'),
      at('fonts/SOURCES.md', 'Fetched from https://cdn.x/a.css with @import url(https://cdn.x);'),
    ],
  )
})

void test('RL-cc6b: a color under packages/view/public is a finding, a shown label is not', () => {
  judge(
    COLOR,
    [
      at('index.html', '<style>body{color:#ff0000}</style>'),
      at('index.html', '<code style="color:#ff0000">x</code>'),
      at('index.html', '<p style="color:red">x</p>'),
      at('index.html', '<code>#0B1418 </code>'),
      at('a.css', 'a{background:hsl(1 2% 3%)}'),
      at('a.svg', '<rect fill="#ff0000"/>'),
      at('a.md', '<b>#ff0000</b>'),
    ],
    [
      at('index.html', '<code>#0B1418</code>\n<span>&#9675;</span>'),
      at('fonts/SOURCES.md', 'a{color:#ff0000}'),
      at('fonts/inter-OFL.txt', '#ff0000'),
    ],
  )
})

void test('RL-f2d7: a literal time under packages/view/public is a finding', () => {
  judge(
    MOTION,
    [
      at('index.html', '<style>body{transition:opacity 2s}</style>'),
      at('a.css', 'a{animation-duration:200ms}'),
      at('app.js', "export const s = { transition: 'opacity 2s' }"),
    ],
    [
      at('index.html', '<style>a{transition:opacity var(--duration-fast)}</style>'),
      at('fonts/SOURCES.md', 'a{transition:opacity 2s}'),
    ],
  )
})

void test('RL-80f5: the network under packages/view/public is a finding, in a script block too', () => {
  judge(
    NETWORK,
    [
      at('index.html', '<script>fetch("/x")</script>'),
      at('index.html', '<script type="module">\nnew WebSocket("ws://x")\n</script>'),
      at('index.html', `<button onclick="fetch('/x')">go</button>`),
      at('app.js', "fetch('/x')"),
      ['index.html', '<script>fetch("/x")</script>'],
    ],
    [
      at('index.html', '<script type="application/json">{"fetch": "fetch(1)"}</script>'),
      at('index.html', '<p>fetch("/x")</p>'),
      at('fonts/SOURCES.md', '<script>fetch("/x")</script>'),
    ],
  )
})

void test('RL-80f5: a script block finding names the line in the HTML file', () => {
  inTemp((dir) => {
    const file = 'packages/view/public/index.html'
    put(dir, file, '<html>\n<body>\n<script>\nconst a = 1\nfetch("/x")\n</script>\n')
    assert.deepEqual(
      findingsOf(NETWORK, dir, [file]).map((finding) => finding.line),
      [5],
    )
  })
})

void test('RL-dd44: a style prop in a script under packages/view/public is a finding', () => {
  judge(
    STYLE,
    [at('app.jsx', "export const A = () => <div style={{ color: 'red' }} />")],
    [at('app.jsx', 'export const A = () => <div className="a" />')],
  )
})

void test('RL-7e6c: a second component under packages/view/public is a finding', () => {
  judge(
    COMPONENTS,
    [at('Two.jsx', 'export const One = () => <a />\nexport const Two = () => <b />')],
    [at('One.jsx', 'export const One = () => <a />')],
  )
})

void test('FR-12: every React script judges the real brand page with no exemption by name', () => {
  for (const script of [IMPORTS, COLOR, STYLE, MOTION, NETWORK, COMPONENTS]) {
    const source = readFileSync(join(root, '.paqad/scripts/rules/react', `${script}.mjs`), 'utf8')
    assert.doesNotMatch(source, /brand\.html/, script)
    assert.deepEqual(findingsOf(script, root, [BRAND]), [], script)
  }
})
