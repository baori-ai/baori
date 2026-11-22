import type { GuardStart } from '../guard-process.js'

/**
 * The guard's command line: always fakes mode on 127.0.0.1 under --dev, the one place Momo runs without a licence
 * grant, then the files, the view and any live flags.
 */
export function guardArgs(start: GuardStart, live: readonly string[]): string[] {
  const { view, samples } = start
  return [
    'serve',
    '--mode',
    'fakes',
    '--addr',
    `127.0.0.1:${String(start.port)}`,
    '--dev',
    ...['--plans', start.plans, '--entries', start.entries, '--keys', start.keys],
    ...['--connections', start.connections, '--tools', start.tools, '--worker', start.worker],
    ...['--store', start.store, '--store-config', start.storeConfig],
    ...(view === undefined ? [] : ['--view', view]),
    ...(samples === undefined ? [] : ['--samples', samples]),
    ...live,
  ]
}
