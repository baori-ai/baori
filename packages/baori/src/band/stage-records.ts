import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import type { PaqadStageRecord } from '../seams/ai-first.js'

const outcomes = ['running', 'passed', 'failed', 'paused']

/** Where the bundled Paqad writes its stage records, one JSON object per line (a builder choice). */
const stageRecordsPath = (root: string): string => join(root, '.baori', 'paqad', 'stages.jsonl')

const isStage = (value: unknown): value is PaqadStageRecord => {
  const v = value as Partial<PaqadStageRecord> | null
  return (
    typeof v === 'object' &&
    v !== null &&
    typeof v.change === 'string' &&
    typeof v.stage === 'string' &&
    typeof v.recorded_at === 'string' &&
    typeof v.outcome === 'string' &&
    outcomes.includes(v.outcome)
  )
}

/** The records, or null when the file is missing or damaged: the band then says the status is not available. */
export async function readStageRecords(root: string): Promise<readonly PaqadStageRecord[] | null> {
  try {
    const text = await readFile(stageRecordsPath(root), 'utf8')
    const records = text
      .split('\n')
      .filter((line) => line.trim() !== '')
      .map((line) => JSON.parse(line) as unknown)
    return records.every(isStage) ? records : null
  } catch {
    return null
  }
}
