import { test } from 'node:test'

import { judge } from './rule-support/react-rule-harness.js'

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
