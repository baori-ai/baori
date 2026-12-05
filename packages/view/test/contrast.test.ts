import assert from 'node:assert/strict'
import { test } from 'node:test'

import { tokenValue } from './tokens-support.js'

type Theme = 'light' | 'dark'

const hexOf = (name: string, theme: Theme): string => {
  const value = tokenValue(name)
  const pair = /^light-dark\((.+?),\s*(.+)\)$/.exec(value)
  const picked = pair === null ? value : ((theme === 'light' ? pair[1] : pair[2]) ?? '')
  const reference = /^var\((--[\w-]+)\)$/.exec(picked.trim())?.[1]
  return reference === undefined ? picked.trim() : hexOf(reference, theme)
}

const channel = (part: string): number => {
  const value = Number.parseInt(part, 16) / 255
  return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
}

const luminance = (hex: string): number => {
  const [r = '0', g = '0', b = '0'] = /^#(..)(..)(..)$/.exec(hex)?.slice(1) ?? []
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}

const contrast = (one: string, other: string): number => {
  const [high, low] = [luminance(one), luminance(other)].sort((a, b) => b - a) as [number, number]
  return (high + 0.05) / (low + 0.05)
}

const THEMES: readonly Theme[] = ['light', 'dark']
const CANVASES = ['--color-background', '--color-surface']

void test('AC-45: line, lock and outline tokens reach 3 to 1 on both canvases', () => {
  for (const theme of THEMES) {
    for (const canvas of CANVASES) {
      for (const token of [
        '--color-muted',
        '--color-accent',
        '--color-text',
        '--color-attention',
      ]) {
        const ratio = contrast(hexOf(token, theme), hexOf(canvas, theme))
        assert.ok(ratio >= 3, `${token} on ${canvas} in ${theme} is ${String(ratio)}`)
      }
    }
  }
})

void test('AC-45: the failed and parked words reach text contrast on both canvases', () => {
  for (const theme of THEMES) {
    for (const canvas of CANVASES) {
      const ratio = contrast(hexOf('--color-attention', theme), hexOf(canvas, theme))
      assert.ok(ratio >= 4.5, `${canvas} in ${theme} is ${String(ratio)}`)
    }
  }
})

void test('the story words reach text contrast on the stage and the raised face in both themes', () => {
  for (const theme of THEMES) {
    for (const canvas of ['--color-stage', '--color-surface-raised']) {
      for (const token of [
        '--color-text',
        '--color-muted',
        '--color-accent',
        '--color-attention',
      ]) {
        const ratio = contrast(hexOf(token, theme), hexOf(canvas, theme))
        assert.ok(ratio >= 4.5, `${token} on ${canvas} in ${theme} is ${String(ratio)}`)
      }
    }
  }
})

void test('the focus color reaches 3 to 1 on every canvas of the story in both themes', () => {
  for (const theme of THEMES) {
    for (const canvas of [...CANVASES, '--color-stage', '--color-surface-raised']) {
      const ratio = contrast(hexOf('--color-focus', theme), hexOf(canvas, theme))
      assert.ok(ratio >= 3, `focus on ${canvas} in ${theme} is ${String(ratio)}`)
    }
  }
})

// @obligation AC-1403
void test('AC-1403: the dark danger colour reaches 4.8 to 1 on the surface and the stage', () => {
  for (const canvas of ['--color-surface', '--color-stage']) {
    const ratio = contrast(hexOf('--color-danger', 'dark'), hexOf(canvas, 'dark'))
    assert.ok(ratio >= 4.8, `danger on ${canvas} in dark is ${String(ratio)}`)
  }
})

void test('AC-84: the status words and rule chips reach 4.5 to 1 from kit tokens on every page ground in both themes', () => {
  const words = [
    '--color-text',
    '--color-muted',
    '--color-accent',
    '--color-attention',
    '--color-danger',
    '--color-success',
  ]
  for (const theme of THEMES) {
    for (const ground of [...CANVASES, '--color-surface-2', '--color-selected']) {
      for (const word of words) {
        const ratio = contrast(hexOf(word, theme), hexOf(ground, theme))
        assert.ok(ratio >= 4.5, `${word} on ${ground} in ${theme} is ${String(ratio)}`)
      }
    }
  }
})
