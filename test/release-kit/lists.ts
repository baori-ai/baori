import { createHash } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { basename } from 'node:path'

export const LISTS = ['guard.cdx.json', 'deploy.cdx.json'] as const

/** Writes the list a build makes beside a stand-in program: CycloneDX 1.6 with that program's sha256. */
export const listFor = (program: string): string => {
  const content = createHash('sha256').update(readFileSync(program)).digest('hex')
  const list = {
    bomFormat: 'CycloneDX',
    specVersion: '1.6',
    metadata: { component: { name: basename(program), hashes: [{ alg: 'SHA-256', content }] } },
    components: [{ type: 'library', name: 'stdlib' }],
  }
  const file = `${program}.cdx.json`
  writeFileSync(file, `${JSON.stringify(list)}\n`)
  return file
}
