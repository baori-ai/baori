import { basename, join } from 'node:path'

import { connectionUnreachable } from '../../errors/config/grants.js'
import { setResolver } from '../../connections/resolve.js'
import { camelCase } from '../../names.js'
import { loadModule, type Project } from '../../project/load-project.js'

/** Loads every shared fake file and maps each to a connection named after the file. */
export async function loadFakes(project: Project): Promise<Map<string, unknown>> {
  const fakes = new Map<string, unknown>()
  for (const file of project.fakeFiles) {
    const loaded = await loadModule(join(project.root, file))
    const name = basename(file, '.ts')
    const client = loaded[camelCase(name)]
    if (client !== undefined) fakes.set(name, client)
  }
  return fakes
}

/**
 * Makes this.connection() reach the in-process fakes only. A name with no fake is refused with a
 * sentence, never sent anywhere: live drivers are later work.
 */
export function useFakes(fakes: ReadonlyMap<string, unknown>): void {
  setResolver((name) => {
    if (fakes.has(name)) return fakes.get(name)
    throw connectionUnreachable(
      name,
      `has no fake in app/fakes/${name}.ts, and this worker runs on fakes, so it reaches nothing. ` +
        `Add app/fakes/${name}.ts exporting ${camelCase(name)}`,
    )
  })
}
