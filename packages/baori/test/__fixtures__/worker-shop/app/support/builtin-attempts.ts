import { close, open, url } from 'node:inspector'
import { enableCompileCache } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { writeHeapSnapshot } from 'node:v8'
import { WASI } from 'node:wasi'

interface Ask {
  readonly target?: string | undefined
}

/** The other built-ins that might write or load past the permission model. */
export const builtinAttempts: Readonly<Record<string, (ask: Ask) => unknown>> = {
  heapSnapshot: ({ target = '' }) => writeHeapSnapshot(target),
  heapSnapshotInScratch: () => writeHeapSnapshot(join(tmpdir(), 'made.heapsnapshot')),
  report: ({ target = '' }) => process.report.writeReport(target),
  reportInScratch: () => process.report.writeReport(join(tmpdir(), 'made-report.json')),
  compileCache: ({ target = '' }) => enableCompileCache(target),
  inspector: () => {
    open(0)
    const address = url()
    close()
    return address
  },
  wasi: ({ target = '' }) => new WASI({ version: 'preview1', preopens: { '/': target } }),
  addon: ({ target = '' }) => {
    process.dlopen({ exports: {} }, target)
  },
}
