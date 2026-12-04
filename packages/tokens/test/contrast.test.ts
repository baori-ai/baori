import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

type Scheme = 'light' | 'dark'

const source = (path: string): string =>
  readFileSync(new URL(`../src/${path}`, import.meta.url), 'utf8')
const declared = new Map(
  [...source('tokens.css').matchAll(/(--[a-z0-9-]+):\s*([^;]+);/g)].map((m) => [
    m[1] ?? '',
    (m[2] ?? '').trim(),
  ]),
)

const valueIn = (name: string, scheme: Scheme): string => {
  const raw = declared.get(name)
  assert.ok(raw !== undefined, `no token ${name}`)
  const themed = /^light-dark\((.+?),\s*(.+)\)$/.exec(raw)
  const picked = (themed ? themed[scheme === 'light' ? 1 : 2] : raw)?.trim() ?? ''
  const pointer = /^var\((--[a-z0-9-]+)\)$/.exec(picked)?.[1]
  return pointer === undefined ? picked : valueIn(pointer, scheme)
}

const channel = (hex: string, at: number): number => {
  const value = Number.parseInt(hex.slice(at, at + 2), 16) / 255
  return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
}
const brightness = (hex: string): number =>
  0.2126 * channel(hex, 1) + 0.7152 * channel(hex, 3) + 0.0722 * channel(hex, 5)
const ratio = (front: string, back: string): number => {
  const [lighter, darker] = [brightness(front), brightness(back)].sort((a, b) => b - a)
  return ((lighter ?? 0) + 0.05) / ((darker ?? 0) + 0.05)
}

const WORDS = ['text', 'muted', 'accent', 'attention', 'danger', 'success']
const DATA = ['data-public', 'data-internal', 'data-personal', 'data-secret']
const GROUNDS = ['background', 'surface', 'surface-2', 'selected']
const TINTS: readonly (readonly [string, string])[] = [
  ['attention', 'attention-tint'],
  ['success', 'success-tint'],
  ['danger', 'danger-tint'],
  ['on-accent', 'accent'],
  ...DATA.map((tint): [string, string] => ['text', tint]),
]
const MARKS = ['control', 'focus', 'untrusted', 'accent']
const SCHEMES = ['light', 'dark'] as const

// @obligation AC-50
void test('AC-50 AC-1: every text colour reaches 4.5 to 1 on every ground in both themes', () => {
  const pairs = SCHEMES.flatMap((scheme) =>
    GROUNDS.flatMap((ground) => WORDS.map((word) => ({ scheme, ground, word }))),
  )
  const low = pairs.flatMap(({ scheme, ground, word }) => {
    const found = ratio(valueIn(`--color-${word}`, scheme), valueIn(`--color-${ground}`, scheme))
    return found < 4.5 ? [`${scheme}: ${word} on ${ground} is ${found.toFixed(2)}`] : []
  })
  assert.equal(pairs.length, 48)
  assert.deepEqual(low, [])
})

void test('AC-1: each class word, status word and button word reaches 4.5 to 1 on its tint in both themes', () => {
  const low = SCHEMES.flatMap((scheme) =>
    TINTS.flatMap(([word, ground]) => {
      const found = ratio(valueIn(`--color-${word}`, scheme), valueIn(`--color-${ground}`, scheme))
      return found < 4.5 ? [`${scheme}: ${word} on ${ground} is ${found.toFixed(2)}`] : []
    }),
  )
  assert.deepEqual(low, [])
})

void test('AC-1: controls, the focus ring and the untrusted border reach 3 to 1 on canvas and surface in both themes', () => {
  const low = SCHEMES.flatMap((scheme) =>
    ['background', 'surface'].flatMap((ground) =>
      MARKS.flatMap((mark) => {
        const found = ratio(
          valueIn(`--color-${mark}`, scheme),
          valueIn(`--color-${ground}`, scheme),
        )
        return found < 3 ? [`${scheme}: ${mark} on ${ground} is ${found.toFixed(2)}`] : []
      }),
    ),
  )
  assert.deepEqual(low, [])
})

void test('AC-1: the four data class tints differ from each other and from danger in both themes', () => {
  for (const scheme of SCHEMES) {
    const tints = DATA.map((name) => valueIn(`--color-${name}`, scheme))
    assert.equal(
      new Set([...tints, valueIn('--color-danger', scheme)]).size,
      DATA.length + 1,
      scheme,
    )
  }
})

// @obligation AC-50
void test('AC-50: the two theme files pin light and dark, and tokens.css follows the reader by default', () => {
  assert.match(source('tokens.css'), /color-scheme: light dark;/)
  assert.match(
    source('themes/light.css'),
    /data-theme='light'\][^{]*\{\s*color-scheme: light;\s*\}/,
  )
  assert.match(source('themes/dark.css'), /data-theme='dark'\][^{]*\{\s*color-scheme: dark;\s*\}/)
  assert.notEqual(valueIn('--color-background', 'light'), valueIn('--color-background', 'dark'))
})

// @obligation AC-50
void test('AC-50: a pair below 4.5 to 1 is caught by the ratio', () => {
  assert.ok(ratio('#A2B6BF', '#FCFDFD') < 4.5)
  assert.ok(ratio('#15272D', '#FFFFFF') > 15)
})
