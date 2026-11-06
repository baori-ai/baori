import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, posix } from 'node:path'
import { test } from 'node:test'

import { findingsOf, src } from './rule-support/react-rule-harness.js'

type Case = readonly [file: string, text: string]

const TOKENS = ':root{--duration-fast:120ms;--ease-standard:ease-out}\n'

const countOf = (script: string, [file, text]: Case): number => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-evasion-'))
  try {
    const path = posix.normalize(`${src}${file}`)
    for (const [where, body] of [
      [`${src}tokens.css`, TOKENS],
      [path, text],
    ] as const) {
      mkdirSync(dirname(join(dir, where)), { recursive: true })
      writeFileSync(join(dir, where), body)
    }
    return findingsOf(script, dir, [path]).length
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

const judge = (script: string, flagged: readonly Case[], clean: readonly Case[]): void => {
  const missed = flagged.filter((one) => countOf(script, one) === 0)
  const wrong = clean.filter((one) => countOf(script, one) > 0)
  assert.deepEqual({ missed, wrong }, { missed: [], wrong: [] })
}

void test('RL-2d58: protocol-relative, node_modules and off-origin loads are findings', () => {
  judge(
    'styling/003-imports-allowed',
    [
      ['a.css', '@import "//cdn.tailwindcss.com/tailwind.css";'],
      ['a.css', '@import url(//fonts.googleapis.com/css2?family=Inter);'],
      ['a.css', '@IMPORT "https://cdn.x/a.css";'],
      ['a.css', '@import "../../../node_modules/tailwindcss/index.css";'],
      ['a.css', '@font-face{font-family:x;src:url(https://cdn.x/f.woff2)}'],
      ['a.css', '@font-face{font-family:x;src:url(//cdn.x/f.woff2)}'],
      ['a.scss', '@use "https://cdn.x/y";'],
      ['a.less', '@import (css) url(https://cdn.x/y.css);'],
      ['A.tsx', "import x from '//esm.sh/lucide-react'\nexport default x"],
      ['A.tsx', "import { X } from '../../../node_modules/lucide-react'\nexport { X }"],
      ['A.tsx', "import { X } from '../../baori/src/x'\nexport { X }"],
      ['A.mts', "import x from 'lucide-react'\nexport default x"],
      ['A.tsx', 'export const A = () => <link rel="stylesheet" href="https://cdn.x.com" />'],
      ['A.tsx', 'export const A = () => <script src="//cdn.x/x.js" />'],
      ['A.tsx', "export const A = () => <style>{'@import url(https://cdn.x/a.css);'}</style>"],
      ['A.ts', "createElement('link', { rel: 'stylesheet', href: 'https://cdn.x/a.css' })"],
      ['index.html', '<link rel="stylesheet" href="https://cdn.x/y.css">'],
      ['icon.svg', '<svg><image href="https://cdn.x/a.png"/></svg>'],
    ],
    [
      ['a.css', '@import "./local.css";\n@font-face{src:url(/fonts/a.woff2)}'],
      [
        'a.css',
        '@font-face{src:url(../public/fonts/a.woff2)}\na{background:url(data:image/png,A)}',
      ],
      ['A.tsx', 'export const A = () => <a href="https://baori.dev/docs">docs</a>'],
      ['A.tsx', "export const A = () => <p>{'see https://cdn.x for why not'}</p>"],
      ['A.tsx', "import './local.css'\nimport x from '../public/a'\nexport default x"],
      ['A.ts', "createElement('a', { href: 'https://baori.dev' })"],
      ['icon.svg', '<svg xmlns="http://www.w3.org/2000/svg"><use href="#a"/></svg>'],
    ],
  )
})

void test('AC-12: arithmetic, templates, ternaries, case and the wrong token kind are findings', () => {
  judge(
    'motion/001-motion-values-from-tokens',
    [
      ['a.css', 'a{transition-duration:calc(var(--duration-fast)*50)}'],
      ['a.css', 'a{transition:opacity var(--duration-fast) 200MS}'],
      ['a.css', 'a{TRANSITION:opacity 2s}'],
      ['a.css', 'a{transition-duration:var(--ease-standard)}'],
      ['a.css', 'a{transition-timing-function:var(--duration-fast)}'],
      ['a.scss', 'a{transition:opacity 2s}'],
      ['a.less', 'a{animation-delay:2s}'],
      ['index.html', '<div style="transition:opacity 2s"></div>'],
      ['A.tsx', 'const s = { transition: `opacity ${d}ms var(--ease-standard)` }'],
      ['A.tsx', 'const s = { transition: `opacity 200ms` }'],
      ['A.tsx', "const s = { animationDuration: on ? '200ms' : '100ms' }"],
      ['A.tsx', 'const s = { transitionDuration: on ? 200 : 100 }'],
      ['A.ts', "el.style?.['transition'] = 'opacity 2s'"],
      ['A.mts', "const s = { transition: 'opacity 2s' }"],
    ],
    [
      ['a.css', 'a{transition:opacity var(--duration-fast) var(--ease-standard)}'],
      ['a.css', 'a{transition-duration:var(--duration-fast)}'],
      ['a.css', 'a{transition-timing-function:var(--ease-standard)}'],
      ['a.scss', 'a{transition:none}'],
      ['A.tsx', "const s = { transition: on ? 'opacity var(--duration-fast)' : 'none' }"],
      ['A.tsx', 'const s = { transition: `opacity var(--duration-fast)` }'],
      ['A.tsx', 'const s = { animationDuration: held }'],
    ],
  )
})

const TWO = (make: string): string =>
  `function One() { return ${make}('a') }\nfunction Two() { return ${make}('b') }\n`

void test('AC-11: statics, object members, nested, lazy, .ts and aliased makers all count', () => {
  judge(
    'components/001-one-component-per-file',
    [
      [
        'Card.tsx',
        'export function Card() { return <div /> }\nCard.Header = function Header() { return <h1 /> }',
      ],
      ['Card.tsx', 'export const Card = () => <div />\nCard.Header = () => <h1 />'],
      ['Parts.tsx', 'export const Parts = { A: () => <a />, B: () => <b /> }'],
      [
        'Outer.tsx',
        'export function Outer() { function Inner() { return <i /> }\nreturn <Inner /> }',
      ],
      ['Outer.tsx', 'export const Outer = () => { const Inner = () => <i />\nreturn <Inner /> }'],
      [
        'Page.tsx',
        "export function Page() { return <div /> }\nexport const Other = lazy(() => import('./Other'))",
      ],
      ['Two.ts', `import { createElement } from 'react'\n${TWO('createElement')}`],
      ['Two.mts', `import { createElement } from 'react'\n${TWO('createElement')}`],
      ['Two.tsx', `import { createElement as h } from 'react'\n${TWO('h')}`],
      ['Two.tsx', `import React from 'react'\nconst h = React.createElement\n${TWO('h')}`],
      ['Two.tsx', `import React from 'react'\nconst { createElement: h } = React\n${TWO('h')}`],
    ],
    [
      [
        'One.tsx',
        'export function One() { const all = [1].map((n) => <i key={n} />)\nreturn <div>{all}</div> }',
      ],
      ['One.tsx', 'const helper = () => <i />\nexport const One = () => <div>{helper()}</div>'],
      ['One.tsx', "export const One = () => <div />\nOne.displayName = 'One'"],
      ['Card.tsx', 'const Card = () => <a />\nexport default memo(Card)'],
      ['Lazy.tsx', "export const Lazy = lazy(() => import('./Other'))"],
      [
        'Dom.ts',
        "export function Make() { return document.createElement('div') }\nexport function Other() { return document.createElement('a') }",
      ],
      ['limits.ts', 'export const Max = 3\nexport function Clamp(a: number) { return a }'],
      [
        'useShown.tsx',
        'export const useShown = (on: boolean) => { const Shown = on ? <a /> : <b />\nreturn Shown }',
      ],
      ['icons.tsx', 'const icons = { a: () => <a />, b: () => <b /> }\nexport { icons }'],
    ],
  )
})

void test('AC-9: call, apply, bind, destructuring, parent frames and Reflect are findings', () => {
  judge(
    'state/001-network-only-in-data',
    [
      ['useA.ts', "fetch.call(window, '/x')"],
      ['useA.ts', 'export const f = fetch.bind(window)'],
      ['useA.ts', "window.fetch.apply(window, ['/x'])"],
      ['useA.ts', "const { fetch: f } = window\nf('/x')"],
      ['useA.ts', 'const { fetch } = globalThis\nexport { fetch }'],
      ['useA.ts', "window.parent.fetch('/x')"],
      ['useA.ts', "window.top.fetch('/x')"],
      ['useA.ts', "Reflect.construct(WebSocket, ['ws://x'])"],
      ['useA.ts', "Reflect.apply(fetch, window, ['/x'])"],
      ['useA.ts', "navigator.sendBeacon.call(navigator, '/x')"],
      ['useA.ts', 'const { sendBeacon: b } = navigator\nexport { b }'],
      ['useA.ts', 'export const f = fetch'],
      ['hook.mts', "fetch('/x')"],
      ['hook.cts', "fetch('/x')"],
      ['hook.cjs', "fetch('/x')"],
    ],
    [
      ['useA.ts', 'const { data } = window\nexport { data }'],
      ['useA.ts', "api.fetch('/x')\nquery.fetch.call(x)\nrepo.call(x)"],
      ['useA.ts', "window.parent.postMessage('x', '*')\nReflect.construct(Date, [])"],
      ['data/load.ts', "fetch.call(window, '/x')\nconst { fetch: f } = window\nexport { f }"],
      ['data/load.mts', "fetch('/x')"],
    ],
  )
})

void test('AC-7: hex in every text file, drop-shadow names and canvas colors are findings', () => {
  judge(
    'styling/001-no-color-literals',
    [
      ['icon.svg', '<rect fill="#ff0000"/>'],
      ['theme.json', '{"danger":"#ff0000"}'],
      ['x.html', '<p style="color:#ff0000"></p>'],
      ['A.scss', '$danger: #ff0000;'],
      ['A.less', '@danger: #ff0000;'],
      ['A.mts', "const c = '#ff0000'"],
      ['a.css', 'a{filter:drop-shadow(0 0 2px red)}'],
      ['A.tsx', "const s = { filter: 'drop-shadow(0 0 2px red)' }"],
      ['A.ts', "ctx.fillStyle = 'tomato'"],
      ['A.ts', "ctx.strokeStyle = 'navy'"],
      ['A.ts', "el.style.setProperty('color', 'tomato')"],
    ],
    [
      ['a.css', 'a{filter:blur(2px)}'],
      ['x.html', '<a href="#abc">top</a>'],
      ['icon.svg', '<use href="#abc"/>'],
      ['logo.png', '#ff0000'],
      ['f.woff2', '#ff0000'],
      ['A.ts', "el.style.setProperty('--x', 'var(--color-accent)')"],
    ],
  )
})

void test('AC-8: aliases of the makers, style tags and a literal transform are findings', () => {
  judge(
    'styling/002-style-prop-allowlist',
    [
      ['A.tsx', "const h = React.createElement\nh('div', { style: { color: 'red' } })"],
      ['A.tsx', "const { createElement: h } = React\nh('div', { style: { color: 'red' } })"],
      ['A.tsx', "jsx('div', { style: { color: 'red' } })"],
      ['A.tsx', "export const A = () => <style>{'.a{font-size:13px}'}</style>"],
      ['A.ts', "createElement('style', null, '.a{font-size:13px}')"],
      ['A.tsx', "export const A = () => <div style={{ transform: 'scale(1.2)' }} />"],
      ['A.tsx', 'export const A = () => <div style={{ transform: `scale(2)` }} />'],
      ['A.tsx', "export const A = () => <div style={{ transform: on ? 'scale(1)' : 'none' }} />"],
      ['A.ts', "createElement('i', { style: { transform: 'scale(2)' } })"],
    ],
    [
      ['A.tsx', 'export const A = () => <div style={{ transform: `scale(${s})` }} />'],
      [
        'A.tsx',
        'export const A = () => <div style={{ transform: on ? `scale(${s})` : "none" }} />',
      ],
      ['A.tsx', 'export const A = () => <div style={{ transform: place(x) }} />'],
      ['A.ts', "const el = document.createElement('style')\nexport { el }"],
      ['A.ts', 'const make = document.createElement\nmake("div", { style: 1 })'],
    ],
  )
})

const manifest = (name: string, version: string): Case => [
  '../package.json',
  JSON.stringify({ devDependencies: { [name]: version } }),
]

void test('AC-10: an allowed dev name at an alias or a url is a finding, a range is not', () => {
  judge(
    'dependencies/001-allowlist-and-pins',
    [
      manifest('esbuild', 'npm:evil@1.0.0'),
      manifest('typescript', 'git+https://evil/x.git'),
      manifest('tsx', 'github:evil/x'),
      manifest('@types/node', 'file:../x'),
      manifest('@types/react', 'https://evil/x.tgz'),
    ],
    [manifest('esbuild', '^0.25.0'), manifest('typescript', '5.9.0'), manifest('tsx', 'latest')],
  )
})
