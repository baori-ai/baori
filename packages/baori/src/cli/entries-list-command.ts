import { runConfig } from '../compile/config/run-config.js'
import { compileEntries } from '../compile/entries/compile-entries.js'
import { readEntries } from '../compile/entries/run-entries.js'
import { loadProject } from '../project/load-project.js'
import { waysTable } from './entries/table.js'
import type { Io } from './io.js'

/** baori entries:list: every way in, compiled fresh from entries/ (a config that cannot load stops it with its sentence); --json prints the document. */
export async function entriesListCommand(
  { json }: { readonly json: boolean },
  io: Io,
): Promise<number> {
  const config = await runConfig(io.cwd)
  const project = await loadProject(io.cwd, config.connections, config.project)
  const entries = compileEntries(project, await readEntries(project))
  if (json) io.out(JSON.stringify(entries))
  else if (entries.routes.length === 0)
    io.out('Nothing is reachable from outside: entries/ routes no agent.')
  else for (const line of waysTable(entries)) io.out(line)
  return 0
}
