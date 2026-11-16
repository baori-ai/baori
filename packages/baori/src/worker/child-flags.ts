import { extname } from 'node:path'
import { fileURLToPath } from 'node:url'

import { connectorFiles } from '../connectors/tools-file.js'
import { packageAllowance, sealedReadAllowance } from '../project/allowance.js'
import { coverageFlags } from '../project/coverage.js'

const extension = extname(fileURLToPath(import.meta.url))

const beside = (path: string): string =>
  fileURLToPath(new URL(`${path}${extension}`, import.meta.url))

/** The file the sealed process runs: the sibling of this one by extension, src with src, dist with dist. */
export const sealedEntry = (): string => beside('./sealed/child-entry')

/**
 * The flags of the sealed process, never inherited from this one. It reads the project's entries
 * less the dot entries, the compiled connector tools and the committed answers, the framework and
 * the installed packages, and writes only to scratch. It is
 * never given the network, a child process, a worker thread or an addon. It has no node:sqlite,
 * which writes past the permission model. The compile child, evaluateInChild, builds its own list.
 * A worker runs it on a snapshot of the project, so origin names the project whose packages it reads.
 */
export function sealedFlags(root: string, scratch: string, origin: string = root): string[] {
  const reads = [...sealedReadAllowance(root), ...packageAllowance(origin)]
  return [
    '--permission',
    '--no-experimental-sqlite',
    ...[...new Set(reads)].map((path) => `--allow-fs-read=${path}`),
    ...connectorFiles(root).map((path) => `--allow-fs-read=${path}`),
    `--allow-fs-read=${scratch}`,
    `--allow-fs-write=${scratch}`,
    ...coverageFlags(beside('../compile/evaluate/coverage-hook')),
    '--import',
    beside('../compile/evaluate/resolve-hook'),
  ]
}
