import { execFileSync } from 'node:child_process'
import { chmodSync, mkdirSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

import { PROGRAM } from './mac.mjs'

export const LINUX_MODULE = 'helpers/presence/linux'

/**
 * Builds the Linux helper for this machine's own processor, as PKCS#11 needs cgo. The test build takes any PKCS#11
 * library and names its store software; the release build does not contain that code.
 */
export function buildLinux({ root, out, testBuild }) {
  const file = join(out, testBuild ? `${PROGRAM}-testbuild` : PROGRAM)
  mkdirSync(out, { recursive: true })
  const args = ['build', '-trimpath', '-mod=readonly', '-ldflags=-s -w', '-o', file]
  if (testBuild) args.push('-tags', 'softwarekey')
  execFileSync('go', [...args, '.'], {
    cwd: join(root, LINUX_MODULE),
    stdio: ['ignore', 'pipe', 'pipe'],
    env: { ...process.env, CGO_ENABLED: '1' },
  })
  chmodSync(file, 0o755)
  return file
}
