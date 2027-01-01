import type { Step } from '@baori/contract'

import { titleOf } from '../words.js'

/** How many letters stand on one line of a story's step box, counted low so that wide letters fit too. */
const LETTERS = 18

/** The most lines each of the two texts takes. The step detail panel holds the rest. */
const MOST_LINES = 6

/** What a story's step box is made of once its fallback took over: lines of each text, the status, and the room it has. */
const FALLBACK_LINE = 14.4
const TITLE_LINE = 16.8
const STATUS_AND_GAPS = 19
const HAS = 80

const PART = 8

/** How many lines a text takes, each word kept whole unless it is longer than a line. */
const linesOf = (text: string): number => {
  let lines = 1
  let taken = 0
  for (const word of text.split(/\s+/u)) {
    const together = taken === 0 ? word.length : taken + 1 + word.length
    if (together <= LETTERS) {
      taken = together
    } else {
      const own = Math.max(1, Math.ceil(word.length / LETTERS))
      lines += own - (taken === 0 ? 1 : 0)
      taken = word.length - (own - 1) * LETTERS
    }
  }
  return Math.min(MOST_LINES, lines)
}

/** How much higher a story draws a step that has a fallback, so that the Fallback text and the title are whole in it. */
export const fallbackRoom = (step: Step): number => {
  if (step.orUse === undefined) return 0
  const fallback = linesOf(`Fallback: ${titleOf(step.orUse)}`) * FALLBACK_LINE
  const needs = fallback + linesOf(titleOf(step)) * TITLE_LINE + STATUS_AND_GAPS
  return Math.max(0, Math.ceil((needs - HAS) / PART) * PART)
}
