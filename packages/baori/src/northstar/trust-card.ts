/**
 * The trust card (I29, FR-68, FR-69, AF-D137, AF-D150). It is made on the customer's side from the release facts,
 * with no call to any Eliyce host, and given back as an SVG image to download; nothing is stored. The builder and
 * signers are large and "Baori by Eliyce" small. Before the image is made, the person sees a preview of the names,
 * each ticked, and can untick any. The fingerprint code is computed from every fact plus the release, so the team
 * recomputes it from its own live data; an unticked name is hidden on the card, never changed.
 */
import { createHash } from 'node:crypto'

import type { ReleaseFacts } from './facts.js'
import { riskSentence } from './risk.js'

/** One name on the preview, with its role and whether it shows on the card. */
export interface NameChoice {
  readonly name: string
  readonly role: 'builder' | 'signer'
  readonly ticked: boolean
}

const canonical = (value: unknown): string => {
  if (Array.isArray(value)) return `[${value.map(canonical).join(',')}]`
  if (value !== null && typeof value === 'object') {
    const entries = Object.entries(value as Record<string, unknown>).sort(([a], [b]) =>
      a < b ? -1 : 1,
    )
    return `{${entries.map(([key, item]) => `${JSON.stringify(key)}:${canonical(item)}`).join(',')}}`
  }
  return JSON.stringify(value)
}

/** The fingerprint code: "Release <release> · <six hex>", the same for the same facts and release. */
export function fingerprint(facts: ReleaseFacts): string {
  const digest = createHash('sha256').update(canonical(facts)).digest('hex')
  return `Release ${facts.release} · ${digest.slice(0, 6)}`
}

/** The names preview shown before the image is made: the builder, then each signer, every one ticked. */
export function previewNames(facts: ReleaseFacts): readonly NameChoice[] {
  const signers = facts.signers.map((name) => ({ name, role: 'signer' as const, ticked: true }))
  return [{ name: facts.builder, role: 'builder', ticked: true }, ...signers]
}

/** Unticks the named entries; a name not on the preview is refused with the names it holds. */
export function untick(
  preview: readonly NameChoice[],
  names: readonly string[],
): readonly NameChoice[] {
  const unknown = names.find((name) => !preview.some((choice) => choice.name === name))
  if (unknown !== undefined) {
    const held = preview.map((choice) => choice.name).join(', ')
    throw new Error(`${unknown} is not a name on this card. The names are: ${held}.`)
  }
  return preview.map((choice) =>
    names.includes(choice.name) ? { ...choice, ticked: false } : choice,
  )
}

const escape = (value: string): string =>
  value.replace(/[&<>"']/gu, (c) => `&#${String(c.charCodeAt(0))};`)

const cardWidth = 900
const margin = 40

/** Breaks a text into lines that fit the card at this font size; a word longer than a line is cut. */
function wrap(value: string, size: number): readonly string[] {
  const limit = Math.max(8, Math.floor((cardWidth - 2 * margin) / (size * 0.6)))
  const lines: string[] = []
  let current = ''
  for (const word of value.split(/\s+/u).filter((w) => w !== '')) {
    const pieces = word.match(new RegExp(`.{1,${String(limit)}}`, 'gu')) ?? [word]
    for (const piece of pieces) {
      const joined = current === '' ? piece : `${current} ${piece}`
      if (joined.length <= limit) current = joined
      else {
        lines.push(current)
        current = piece
      }
    }
  }
  return current === '' ? (lines.length === 0 ? [''] : lines) : [...lines, current]
}

/** One text block as tspans, one per wrapped line, and the y the next block may start at. */
function block(y: number, size: number, value: string): { svg: string; end: number } {
  const lines = wrap(value, size)
  const step = Math.round(size * 1.3)
  const spans =
    lines.length === 1
      ? [escape(lines[0] ?? '')]
      : lines.map(
          (text, index) =>
            `<tspan x="${String(margin)}" dy="${index === 0 ? '0' : String(step)}">${escape(text)}</tspan>`,
        )
  const svg = `<text x="${String(margin)}" y="${String(y)}" font-family="sans-serif" font-size="${String(size)}">${spans.join('')}</text>`
  return { svg, end: y + (lines.length - 1) * step }
}

/** Makes the card image from the facts and the ticked names of the preview. Long text wraps and the card grows. */
export function makeTrustCard(facts: ReleaseFacts, preview: readonly NameChoice[]): string {
  const parts: string[] = []
  let y = 48
  const add = (size: number, value: string, gap: number): void => {
    const made = block(y, size, value)
    parts.push(made.svg)
    y = made.end + gap
  }
  add(24, facts.agent, 42)
  for (const choice of preview.filter((entry) => entry.ticked))
    add(40, `${choice.name} (${choice.role})`, 52)
  y += 10
  add(18, riskSentence(facts), 40)
  add(22, fingerprint(facts), 50)
  add(12, 'Baori by Eliyce', 30)
  const height = y
  return [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${String(cardWidth)}" height="${String(height)}">`,
    `<rect width="${String(cardWidth)}" height="${String(height)}" fill="#ffffff"/>`,
    ...parts,
    '</svg>',
  ].join('\n')
}
