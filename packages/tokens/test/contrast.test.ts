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

const WORDS = ['text', 'muted', 'accent', 'attention', 'danger']
const DATA = ['data-public', 'data-internal', 'data-personal', 'data-secret']
const GROUNDS = ['background', 'surface']

// @obligation AC-50
void test('AC-50: every text colour reaches 4.5 to 1 on every ground in both themes', () => {
  const pairs = (['light', 'dark'] as const).flatMap((scheme) =>
    GROUNDS.flatMap((ground) => [...WORDS, ...DATA].map((word) => ({ scheme, ground, word }))),
  )
  const low = pairs.flatMap(({ scheme, ground, word }) => {
    const found = ratio(valueIn(`--color-${word}`, scheme), valueIn(`--color-${ground}`, scheme))
    return found < 4.5 ? [`${scheme}: ${word} on ${ground} is ${found.toFixed(2)}`] : []
  })
  assert.equal(pairs.length, 36)
  assert.deepEqual(low, [])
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
  assert.ok(ratio('#A8B2AF', '#F7F9F9') < 4.5)
  assert.ok(ratio('#0B1418', '#FFFFFF') > 15)
})
