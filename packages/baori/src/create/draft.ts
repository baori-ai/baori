import { readFileSync } from 'node:fs'

import { type DraftDescription, checkDraft } from '@baori/contract'

import { pascalCase } from '../names.js'
import { draftInvalid, draftMissing } from './errors.js'

function textOf(file: string): string {
  try {
    return readFileSync(file, 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') throw draftMissing(file)
    throw error
  }
}

/** Two step ids that would give the same class file. */
function clashes(draft: DraftDescription): readonly string[] {
  const seen = new Map<string, string>()
  const found: string[] = []
  for (const { id } of draft.steps) {
    const before = seen.get(pascalCase(id))
    if (before !== undefined) found.push(`steps ${before} and ${id} give the same class name`)
    seen.set(pascalCase(id), id)
  }
  return found
}

/** Reads the draft description and checks it against draft.json, refusing a bad one with each problem. */
export function readDraftFile(file: string): DraftDescription {
  let value: unknown
  try {
    value = JSON.parse(textOf(file))
  } catch (error) {
    if (error instanceof SyntaxError) throw draftInvalid(file, ['it is not JSON'])
    throw error
  }
  const checked = checkDraft(value)
  if (!checked.ok)
    throw draftInvalid(
      file,
      checked.problems.map((problem) => `${problem.path || '/'} ${problem.message}`),
    )
  const clashing = clashes(checked.value)
  if (clashing.length > 0) throw draftInvalid(file, clashing)
  return checked.value
}
