import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { readToolFile, type ToolRead } from '../../src/project/tool-classes.js'

export const BAORI = "import { Tool } from 'baori'\n"

/** Writes the text as a tool file in a new root and reads it there. */
export function read(text: string, name = 'Odd.ts'): ToolRead {
  const root = mkdtempSync(join(tmpdir(), 'tool-read-'))
  try {
    mkdirSync(join(root, 'app/tools'), { recursive: true })
    writeFileSync(join(root, 'app/tools', name), text)
    return readToolFile(join(root, 'app/tools', name))
  } finally {
    rmSync(root, { recursive: true })
  }
}
