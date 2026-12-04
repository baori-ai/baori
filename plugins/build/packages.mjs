// Copies Baori's own packages into the plugin: baori and mcp under runtime/. The baori package also carries the runtime
// pin and its release key, which the server set-up reads from the package root; a package without one is refused (AC-40).
import { cpSync, existsSync } from 'node:fs'
import { join } from 'node:path'
import { refuse } from './common.mjs'
import { copyDependencies, partsOf } from './closure.mjs'

const PACKAGE_PARTS = {
  baori: ['bin', 'dist', 'package.json', 'runtime-pin.json', 'release-key.pub'],
  mcp: ['bin', 'dist', 'package.json'],
}

/**
 * Copies Baori's baori and mcp packages to runtime/baori and runtime/mcp, and what they import to runtime/node_modules.
 * A package that lists its npm files ships those, so what the server imports is there; one that does not, its parts.
 */
export function copyBaoriPackages(packagesDir, out) {
  const dirs = []
  for (const [name, parts] of Object.entries(PACKAGE_PARTS)) {
    const dir = join(packagesDir, name)
    if (!existsSync(join(dir, 'dist')))
      refuse(`${dir} has no dist folder. Run npm run build first.`)
    if (existsSync(join(out, 'runtime', name)))
      refuse(
        `Paqad's package already has runtime/${name}, where Baori's ${name} package goes. Update plugins/build/assemble.mjs for it.`,
      )
    for (const part of partsOf(dir, parts)) {
      if (!existsSync(join(dir, part)))
        refuse(
          `${dir} has no ${part}, which the plugin needs in runtime/${name}. Add it to the package.`,
        )
      cpSync(join(dir, part), join(out, 'runtime', name, part), { recursive: true })
    }
    dirs.push(dir)
  }
  copyDependencies(dirs, join(out, 'runtime', 'node_modules'))
}
