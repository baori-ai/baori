import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { basename } from 'node:path'

const sha256 = (file) => createHash('sha256').update(readFileSync(file)).digest('hex')

const moduleOf = ({ Path: path, Version: version }) => ({
  type: 'library',
  'bom-ref': `pkg:golang/${path}@${version}`,
  name: path,
  version,
  purl: `pkg:golang/${path}@${version}`,
})

/**
 * The CycloneDX list of what is compiled into a Go program, read from the program itself. A module that a local folder
 * or another module replaced is refused, as its name would say something else than what is inside.
 */
export function sbomOf(program) {
  const said = execFileSync('go', ['version', '-m', '-json', program], { encoding: 'utf8' })
  const info = JSON.parse(said)
  const modules = info.Deps ?? []
  const replaced = modules.find((one) => one.Replace !== undefined && one.Replace !== null)
  if (replaced !== undefined) throw new Error(`${replaced.Path} is replaced, so no list is made.`)
  return {
    bomFormat: 'CycloneDX',
    specVersion: '1.6',
    version: 1,
    metadata: {
      component: {
        type: 'application',
        name: basename(program),
        'bom-ref': info.Path,
        hashes: [{ alg: 'SHA-256', content: sha256(program) }],
      },
    },
    components: [
      ...modules.map(moduleOf),
      moduleOf({ Path: 'stdlib', Version: info.GoVersion.replace(/^go/u, '') }),
    ],
  }
}
