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

const line = (y: number, size: number, value: string): string =>
  `<text x="40" y="${String(y)}" font-family="sans-serif" font-size="${String(size)}">${escape(value)}</text>`

/** Makes the card image from the facts and the ticked names of the preview. */
export function makeTrustCard(facts: ReleaseFacts, preview: readonly NameChoice[]): string {
  const names = preview.filter((choice) => choice.ticked)
  const rows = names.map((choice, index) =>
    line(90 + index * 52, 40, `${choice.name} (${choice.role})`),
  )
  const below = 90 + names.length * 52
  const height = below + 130
  return [
    `<svg xmlns="http://www.w3.org/2000/svg" width="900" height="${String(height)}">`,
    `<rect width="900" height="${String(height)}" fill="#ffffff"/>`,
    line(48, 24, facts.agent),
    ...rows,
    line(below + 10, 18, riskSentence(facts)),
    line(below + 50, 22, fingerprint(facts)),
    line(below + 100, 12, 'Baori by Eliyce'),
    '</svg>',
  ].join('\n')
}
