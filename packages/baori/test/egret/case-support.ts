import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { CaseFile } from '@baori/contract'

import { BuildError } from '../../src/errors/BuildError.js'
import type { Scanner } from '../../src/seams/scrub.js'

export const caseId = 'C-01M89HTRXP29V1Q0SWGP814FR5'

export const projectFolder = (): string => mkdtempSync(join(tmpdir(), 'baori-case-'))

/** A stand-in for the scrub detectors: it finds an email shape and nothing else, and keeps no found text. */
export const emailScanner: Scanner = (text) => {
  const spans = [...text.matchAll(/[\w.]+@[\w.]+\.\w+/gu)].map((found) => ({
    kind: 'email' as const,
    start: found.index,
    end: found.index + found[0].length,
  }))
  return spans.length === 0
    ? { kinds: [], spans }
    : { kinds: [{ kind: 'email', count: spans.length }], spans }
}

export const madeUpCase = (
  summary = 'A made-up customer asks for a refund of a broken kettle.',
): CaseFile => ({
  schema_version: '1.0.0',
  doc_type: 'baori.case',
  id: caseId,
  agent: 'refund',
  summary,
  input: { order: 'made-up-order' },
  expected: { outcome: 'The refund waits for the person.', pauses_for_person: true },
  scrub: {
    scanned_at: '2026-11-24T13:51:02Z',
    scanner: 'baori-scrub',
    scanner_version: '1.0.0',
    replaced: [],
  },
  created_at: '2026-11-24T13:51:02Z',
})

export const codeOf = async (run: () => unknown): Promise<string> => {
  try {
    await run()
  } catch (error) {
    if (error instanceof BuildError) return error.code
    throw error
  }
  return 'no refusal'
}
