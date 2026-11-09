import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const fixtures = fileURLToPath(new URL('./__fixtures__/', import.meta.url))

/** A written project of the given files, beside the fixtures, so BAORI resolves to src. */
export interface Written {
  readonly root: string
  readonly drop: () => void
}

/** Writes files into a fresh project; BAORI in a file becomes the relative path to src/index.js. */
export function projectWith(files: Readonly<Record<string, string>>): Written {
  const root = mkdtempSync(join(fixtures, 'tmp-'))
  for (const [file, text] of Object.entries(files)) {
    const depth = file.split('/').length + 2
    const baori = `${'../'.repeat(depth)}src/index.js`
    mkdirSync(dirname(join(root, file)), { recursive: true })
    writeFileSync(join(root, file), text.replaceAll('BAORI', baori))
  }
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** A config/connections.ts holding the given connections source. */
export const connectionsFile = (body: string): string =>
  `import { defineConnections, env } from 'BAORI'\n\nexport const c = defineConnections(${body})\nvoid env\n`

/** Runs a body over a written project and drops it after. */
export async function within<T>(
  files: Readonly<Record<string, string>>,
  body: (root: string) => Promise<T>,
): Promise<T> {
  const project = projectWith(files)
  try {
    return await body(project.root)
  } finally {
    project.drop()
  }
}
