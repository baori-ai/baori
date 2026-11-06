import assert from 'node:assert/strict'
import { test } from 'node:test'

import { type Case, findingsOf, judge, root } from './rule-support/react-rule-harness.js'

const MOTION = 'motion/001-motion-values-from-tokens'
const COLOR = 'styling/001-no-color-literals'
const TOKEN = 'opacity var(--duration-fast) var(--ease-standard)'

void test('RL-f2d7, AC-12: a literal anywhere in the value expression is a finding', () => {
  judge(
    MOTION,
    [
      [
        'A.tsx',
        `const s = {\n  transition: isOpen\n    ? '${TOKEN}'\n    : 'opacity 200ms ease-in-out, transform 200ms ease-in-out',\n}`,
      ],
      [
        'A.tsx',
        "const s = { transition: on ? 'opacity var(--duration-fast), color 200ms' : 'none' }",
      ],
      ['A.tsx', "const s = { transition: pick(a, 'opacity 2s') }"],
      ['A.tsx', 'const s = { transition: pick(a, 200) }'],
      ['A.tsx', "const s = { transition: 'opacity var(--duration-fast)' + (slow ? ' 2s' : '') }"],
      ['A.tsx', "const s = { 'transition': pick(\n  a,\n  'opacity 2s',\n) }"],
      ['A.tsx', "const s = { ['transition']: 'opacity 2s' }"],
      ['A.ts', "el.style.setProperty('transition', on ? 'opacity 2s' : 'none')"],
      ['A.tsx', "const s = { animation: 'x var(--duration-fast) -2s' }"],
      ['a.css', 'a{animation:x var(--duration-fast) -2s}'],
      ['a.css', 'a{animation:x var(--duration-fast) -.5s}'],
    ],
    [
      ['A.tsx', `const s = {\n  transition: isOpen\n    ? '${TOKEN}'\n    : 'none',\n}`],
      ['A.tsx', `const s = { transition: kind === 'a' ? '${TOKEN}' : 'none' }`],
      ['A.tsx', `const s = { transition: on ? '${TOKEN}' : '' }`],
      ['A.tsx', 'const s = { transition: pick(a) }'],
      ['A.tsx', 'const s = { transition: all[0] }'],
      ['A.ts', 'interface S { transition: string; animation?: "none" }\nexport type { S }'],
      ['A.ts', 'el.style.setProperty("transition", held)'],
      ['a.css', 'a{animation:x-2s var(--duration-fast)}'],
    ],
  )
})

void test('RL-cc6b: a named color as a var() fallback is a finding', () => {
  judge(
    COLOR,
    [
      ['a.css', 'a{color:var(--color-text, black)}'],
      ['a.css', 'a{background:var(--color-canvas,white)}'],
      ['a.css', 'a{color:var(--color-text, var(--color-well, red))}'],
      ['A.tsx', "const s = { color: 'var(--color-text, black)' }"],
      ['A.ts', "el.style.setProperty('color', 'var(--color-text, tomato)')"],
    ],
    [
      ['a.css', 'a{color:var(--color-black)}'],
      ['a.css', 'a{color:var(--color-text, var(--color-well))}'],
      ['a.css', 'a{background:url(red.png)}'],
      ['A.tsx', "const s = { color: 'var(--red)' }"],
    ],
  )
})

void test('RL-80f5, AC-9: a bare reference to a network global as a value is a finding', () => {
  judge(
    'state/001-network-only-in-data',
    [
      ['useRun.ts', "export function useRun(load = fetch) { return load('/runs') }"],
      ['useRun.ts', 'export const client = { get: fetch }'],
      ['useRun.ts', 'export const f = on ? fetch : stub'],
      ['useRun.ts', 'useSWR(url, fetch)'],
      ['useRun.ts', 'export const c = { fetch }'],
      ['useRun.ts', 'export const all = [fetch, stub]'],
      ['useRun.ts', 'export const c = { get: window.fetch }'],
      ['useRun.ts', "export const c = { get: window['fetch'] }"],
      ['useRun.ts', 'export const b = navigator.sendBeacon'],
      ['useRun.ts', 'export const S = on ? WebSocket : Stub'],
      ['useRun.ts', 'export class S extends WebSocket {}'],
      ['useRun.ts', 'export const has = typeof EventSource'],
      ['useRun.ts', 'export const f = fetch as unknown'],
      ['useRun.ts', 'export const b = fetch.bind'],
      ['Run.tsx', 'export const Run = () => <Load with={fetch} />'],
    ],
    [
      ['useRun.ts', 'export function f(load: typeof fetch) { return load }'],
      ['useRun.ts', 'export let s: WebSocket | null = null\nexport const e = x as EventSource'],
      ['useRun.ts', 'interface A extends EventSource { fetch: () => void }\nexport type { A }'],
      ['useRun.ts', 'export type B = XMLHttpRequest'],
      ['useRun.ts', 'export class T implements EventSource {}'],
      ['useRun.ts', 'export const o = { fetch: load }\nexport const a = o.fetch'],
      ['useRun.ts', 'export function a({ fetch: load }) { return load }'],
      ['useRun.ts', "export const word = 'fetch'\nexport const fetchAll = 1"],
      ['Run.tsx', 'export const Run = () => <Load fetch={load} />'],
      ['data/load.ts', 'export const client = { get: fetch }\nexport const c = { fetch }'],
    ],
  )
})

void test('RL-dd44, AC-8: a style tag in raw HTML and a literal made of literals are findings', () => {
  judge(
    'styling/002-style-prop-allowlist',
    [
      [
        'A.tsx',
        "export const A = () => <div dangerouslySetInnerHTML={{ __html: '<style>a{color:red}</style>' }} />",
      ],
      [
        'A.tsx',
        'export const A = () => <div dangerouslySetInnerHTML={{ __html: `<STYLE media="x">${css}</STYLE>` }} />',
      ],
      [
        'A.ts',
        "createElement('div', { dangerouslySetInnerHTML: { __html: '<style>a{}</style>' } })",
      ],
      ['A.tsx', "export const A = () => <div style={{ transform: 'scale(1)' + '' }} />"],
      ['A.tsx', "export const A = () => <div style={{ transform: ('scale(1)' as string) }} />"],
      ['A.tsx', "export const A = () => <div style={{ transform: 'scale(1)' + `` + 'x' }} />"],
    ],
    [
      ['A.tsx', 'export const A = () => <div dangerouslySetInnerHTML={{ __html: safe }} />'],
      [
        'A.tsx',
        "export const A = () => <div dangerouslySetInnerHTML={{ __html: '<p>style</p>' }} />",
      ],
      ['A.tsx', "export const A = () => <div style={{ transform: 'scale(' + s + ')' }} />"],
    ],
  )
})

void test('RL-2d58: a load under an alias, with no space or in raw HTML is a finding', () => {
  judge(
    'styling/003-imports-allowed',
    [
      [
        'A.ts',
        "import { createElement as h } from 'react'\nh('link', { href: 'https://cdn.x/a.css' })",
      ],
      ['A.ts', "const h = React.createElement\nh('script', { src: '//cdn.x/a.js' })"],
      ['A.ts', "const { createElement: h } = React\nh('img', { src: 'https://cdn.x/a.png' })"],
      ['a.css', '@import"https://cdn.x/a.css";'],
      ['a.css', "@import'//cdn.x/a.css';"],
      ['a.css', '@import url(https://cdn.x/a.css);'],
      ['a.scss', '@use"https://cdn.x/y";'],
      ['A.tsx', 'export const s = \'@import"https://cdn.x/a.css";\''],
      ['A.tsx', 'export const h = \'<link rel="stylesheet" href="https://cdn.x/a.css">\''],
    ],
    [
      ['a.css', '@import"./local.css";\n@import\'./other.css\';'],
      ['a.scss', '@use-it "x";\n@forwarded y;'],
      ['A.ts', "import { createElement as h } from 'react'\nh('a', { href: 'https://baori.dev' })"],
      ['A.ts', "const h = pick\nh('link', { href: 'https://cdn.x/a.css' })"],
    ],
  )
})

const ROOT_MANIFEST = '../../../package.json'
const VIEW_MANIFEST = '../package.json'
const shaped = (where: string, field: string, value: unknown): Case => [
  where,
  JSON.stringify({ name: 'x', [field]: value }, null, 2),
]

void test('RL-4af6, AC-10: an override of an allowlisted name is a finding in either manifest', () => {
  const script = 'dependencies/001-allowlist-and-pins'
  judge(
    script,
    [
      shaped(VIEW_MANIFEST, 'overrides', { react: 'npm:preact@10.0.0' }),
      shaped(VIEW_MANIFEST, 'resolutions', { 'react-dom': '18.0.0' }),
      shaped(ROOT_MANIFEST, 'overrides', { react: '18.0.0' }),
      shaped(ROOT_MANIFEST, 'overrides', { 'react@^19': '18.0.0' }),
      shaped(ROOT_MANIFEST, 'overrides', { '@dagrejs/dagre': 'github:evil/x' }),
      shaped(ROOT_MANIFEST, 'overrides', { foo: { react: '18.0.0' } }),
      shaped(ROOT_MANIFEST, 'resolutions', { '**/react': '18.0.0' }),
      shaped(ROOT_MANIFEST, 'resolutions', { 'foo/@dagrejs/dagre@1': '0.1.0' }),
    ],
    [
      shaped(ROOT_MANIFEST, 'overrides', { lodash: '1.0.0', foo: { 'not-react': '1.0.0' } }),
      shaped(ROOT_MANIFEST, 'resolutions', { 'react-is': '19.0.0' }),
      shaped(ROOT_MANIFEST, 'dependencies', { lodash: '^1.0.0' }),
      shaped(VIEW_MANIFEST, 'overrides', {}),
    ],
  )
  assert.deepEqual(findingsOf(script, root, ['package.json', 'packages/view/package.json']), [])
})

void test('RL-4af6, AC-40: vite, playwright and axe-core pass only pinned exact in the view dev list', () => {
  const script = 'dependencies/001-allowlist-and-pins'
  judge(
    script,
    [
      shaped(VIEW_MANIFEST, 'devDependencies', { 'left-pad': '1.0.0' }),
      shaped(VIEW_MANIFEST, 'devDependencies', { '@playwright/test': '1.60.0' }),
      shaped(VIEW_MANIFEST, 'devDependencies', { vite: '^8.0.0' }),
      shaped(VIEW_MANIFEST, 'devDependencies', { playwright: '~1.60.0' }),
      shaped(VIEW_MANIFEST, 'devDependencies', { 'axe-core': 'latest' }),
      shaped(VIEW_MANIFEST, 'dependencies', { vite: '8.0.0' }),
      shaped(VIEW_MANIFEST, 'dependencies', { playwright: '1.60.0' }),
      shaped(VIEW_MANIFEST, 'dependencies', { 'axe-core': '4.14.0' }),
    ],
    [
      shaped(VIEW_MANIFEST, 'devDependencies', {
        vite: '8.0.0',
        playwright: '1.60.0',
        'axe-core': '4.14.0',
      }),
    ],
  )
})
