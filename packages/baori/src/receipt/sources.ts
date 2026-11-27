/**
 * Where the session receipt reads from by default (I14). Builder choice, recorded for the integration step: the
 * bundled Paqad's stage records are handed over as .baori/session/paqad-records.json and the grant the person gave as
 * .baori/session/grant.json; the cases are the real case files under .baori/cases. All three are git-ignored.
 */
import { readdir, readFile } from 'node:fs/promises'
import { join } from 'node:path'

import type { GrantSummary, PaqadStageRecord, ReceiptSources } from '../seams/ai-first.js'

const readJson = async (file: string): Promise<unknown> => {
  try {
    return JSON.parse(await readFile(file, 'utf8')) as unknown
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined
    throw error
  }
}

/** The receipt sources read from the project folder. */
export const fileReceiptSources: ReceiptSources = {
  async paqadRecords(root: string): Promise<readonly PaqadStageRecord[]> {
    const value = await readJson(join(root, '.baori', 'session', 'paqad-records.json'))
    return Array.isArray(value) ? (value as PaqadStageRecord[]) : []
  },
  async caseFiles(root: string): Promise<readonly string[]> {
    try {
      const names = await readdir(join(root, '.baori', 'cases'))
      return names.filter((name) => name.endsWith('.yaml')).map((name) => `.baori/cases/${name}`)
    } catch {
      return []
    }
  },
  async grant(root: string): Promise<GrantSummary | null> {
    const value = await readJson(join(root, '.baori', 'session', 'grant.json'))
    return typeof value === 'object' && value !== null ? (value as GrantSummary) : null
  },
}
